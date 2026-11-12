package node

// selftrain_eval.go — the `eval_job` worker of idle-time self-training (docs/features/network-self-training.md
// section 2.3, ADR-023 slice S2c): runs a few short fixed prompts the gateway sends against one model the node
// holds, at temperature 0, and returns the answers. The gateway scores them; the node never judges itself.
//
// Inputs: a signed `eval_job{job_id, model_digest, tasks[{id, prompt}], max_tokens}` (gateway-signed, still
// validated). Outputs: `command_result{ok:true, eval:{model_digest, outputs[{id, text}], duration_ms}}` or an error.
// Trust boundary: the prompts are gateway data, the answers are model output (untrusted, capped, never executed).
//
// Security controls:
//   - refused before any handler unless the operator enabled self_training with kind eval (HandleEnvelope gate);
//   - the node must itself be idle_ready when the job arrives: every idle condition of selftrain.go has held for
//     idle_after_s and the daily minute budget is not spent. The gateway's belief is never enough (NIST AC-3);
//   - one eval at a time; it honours the allowed_models list and `mode: DISABLED`, and evaluates only a model that
//     is already loaded: an eval never loads or unloads anything, and stops if the model is unloaded meanwhile
//     (NIST AC-6, CM-7; CWE-636);
//   - bounded work: at most 16 tasks, 1000-byte prompts, 256 tokens per answer, 400 bytes of each answer returned,
//     and the daily minute budget is charged (CWE-400, CWE-770);
//   - preempted at once by real work: any in-flight job, sandbox job, background model load or shutdown cancels
//     the running request (`aborted` / `preempted` or `shutdown`) within about 100 ms, well inside preempt_s;
//   - stopped when the machine stops being idle: a fresh probe at most every 2 s (half of preempt_s when that is
//     shorter) ends the job with `aborted` / `idle_lost` when the user returns, the laptop is unplugged, the time
//     window closes, the temperature cap or the daily budget is reached. CPU and GPU utilisation are not judged
//     while the job runs, because the job itself is that load; each task also has a 120 s deadline (NODE-SPEC 11);
//   - no files, no tools, no network, no sandbox: a plain Ollama generation (ADR-004).
// Dependencies: standard library only.

import (
	"context"
	"log"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	evalMaxTasks       = 16
	evalMaxPromptBytes = 1000
	evalMaxTokens      = 256
	evalMaxAnswerBytes = 400
)

var evalIDRe = regexp.MustCompile(`^[a-z0-9_]{1,32}$`)

// evalOwnLoad lists the idle blockers a running eval causes itself; they do not end it.
var evalOwnLoad = map[string]bool{"idle_work": true, "cpu_util": true, "gpu_util": true, "gpu_unknown_model_loaded": true}

// evalStopReason says why a running eval must stop, given the tokens of a fresh idle probe ("" = keep going). Its own
// load never stops it; real work gives "preempted"; any other condition that turned false gives "idle_lost"
// (shared vectors self_training.eval_stop).
func evalStopReason(blockers []string) string {
	for _, b := range blockers {
		switch {
		case evalOwnLoad[b]:
		case b == "active_jobs" || b == "sandbox_busy" || b == "auto_load":
			return "preempted" // real work arrived between the cheap check and the probe
		default:
			return "idle_lost"
		}
	}
	return ""
}

// evalStop reports why running idle work must stop now ("" means keep going). The cheap part runs on every poll:
// shutdown, or real work (an inference job, a sandbox job, a background model load). With full it also takes a fresh
// idle probe and stops when a condition the job did not cause itself turned false. started is when the job began,
// so the minutes it has used so far count against the daily budget before they are booked.
func (n *Node) evalStop(full bool, started time.Time) string {
	select {
	case <-n.stop:
		return "shutdown"
	default:
	}
	if n.Exec.ActiveJobs() > 0 || n.sandboxBusy.Load() || n.autoLoadBusy.Load() || n.modelBusy.Load() {
		return "preempted"
	}
	if !full {
		return ""
	}
	now := time.Now()
	p := n.idleProbe(now)
	_, _, used := n.idle.snapshot()
	p.MinutesUsed = used + now.Sub(started).Minutes()
	return evalStopReason(IdleBlockers(n.Cfg, p))
}

// evalProbeEvery is how often a running eval takes a full idle probe: half of preempt_s, between 0.5 s and 2 s
// (the probe may start a GPU vendor tool, so it is not taken on every 100 ms poll).
func evalProbeEvery(preemptS int) time.Duration {
	d := time.Duration(preemptS) * time.Second / 2
	return max(500*time.Millisecond, min(2*time.Second, d))
}

// evalTask is one prompt of an eval_job.
type evalTask struct{ id, prompt string }

// parseEvalJob validates the eval_job object of a command (NODE-SPEC section 3.2; shared vectors
// self_training.eval_job). ok is false for anything outside the limits; the caller answers invalid_argument.
// SECURITY: allow-list validation of every field at the trust boundary; sizes are bytes (CWE-20, CWE-770).
func parseEvalJob(body map[string]any) (digest string, work []evalTask, maxTok int, ok bool) {
	digest = str(body, "model_digest")
	tasks, _ := body["tasks"].([]any)
	maxTok = int(num(body, "max_tokens"))
	if !hex64.MatchString(digest) || len(tasks) < 1 || len(tasks) > evalMaxTasks || maxTok < 1 || maxTok > evalMaxTokens || num(body, "max_tokens") != float64(maxTok) {
		return "", nil, 0, false
	}
	seen := map[string]bool{}
	for _, t := range tasks {
		m, _ := t.(map[string]any)
		id, prompt := str(m, "id"), str(m, "prompt")
		if !evalIDRe.MatchString(id) || seen[id] || prompt == "" || len(prompt) > evalMaxPromptBytes {
			return "", nil, 0, false
		}
		seen[id] = true
		work = append(work, evalTask{id, prompt})
	}
	return digest, work, maxTok, true
}

// capAnswer turns what the backend generated into the text the node returns: trimmed, valid UTF-8, at most 400
// bytes; a character the cut would split is dropped whole (shared vectors self_training.eval_answer).
// SECURITY: the answer is model output, untrusted text; it is bounded before it leaves the node (CWE-770).
func capAnswer(s string) string {
	ans := strings.ToValidUTF8(strings.TrimSpace(s), "")
	if len(ans) > evalMaxAnswerBytes {
		ans = strings.ToValidUTF8(ans[:evalMaxAnswerBytes], "")
	}
	return ans
}

// evalModelLoaded reports whether the model with this digest is loaded right now (the node's own /api/ps reading).
func (n *Node) evalModelLoaded(digest string) bool {
	for _, r := range n.loaded() {
		if r.Digest == digest {
			return true
		}
	}
	return false
}

// handleEvalJob validates an eval_job, starts the worker in the background and answers when it ends.
func (n *Node) handleEvalJob(cid string, cmd map[string]any) {
	digest, work, maxTok, ok := parseEvalJob(sub(cmd, "eval_job"))
	if !ok {
		n.result(cid, false, "invalid_argument", "invalid eval_job", nil)
		return
	}
	if n.Cfg.Mode == "DISABLED" {
		n.result(cid, false, "permission_denied", "disabled", nil)
		return
	}
	// The model is resolved from the node's own tag list by digest; the gateway's name is never trusted.
	tags, err := n.Ol.Tags()
	if err != nil {
		n.result(cid, false, "unavailable", "backend unavailable", nil)
		return
	}
	name := ""
	for _, t := range tags {
		if t.Digest == digest {
			name = t.Name
			break
		}
	}
	if name == "" {
		n.result(cid, false, "not_found", "model not found", nil)
		return
	}
	if len(n.Cfg.AllowedModels) > 0 && !contains(n.Cfg.AllowedModels, name) {
		n.result(cid, false, "permission_denied", "model_not_allowed", nil)
		return
	}
	// SECURITY: only a model that is loaded right now is evaluated. An eval never loads a model: loading goes through
	// load_model and its resource admission (NODE-SPEC section 4), and idle work must not change what the node serves.
	if !n.evalModelLoaded(digest) {
		n.result(cid, false, "failed_precondition", "model_not_loaded", nil)
		return
	}
	if n.evalBusy.Load() {
		n.result(cid, false, "resource_exhausted", "busy", nil)
		return
	}
	// SECURITY: the node must itself be idle_ready right now: its own readings, held for idle_after_s, with the daily
	// minute budget not spent. A gateway that sends early, or too often, is refused here (NIST AC-3, CWE-400).
	if ready, _ := n.idle.observe(n.Cfg, n.idleProbe(time.Now())); !ready {
		n.result(cid, false, "resource_exhausted", "not_idle", nil)
		return
	}
	if !n.evalBusy.CompareAndSwap(false, true) {
		n.result(cid, false, "resource_exhausted", "busy", nil)
		return
	}
	n.wg.Add(1)
	go func() {
		defer n.wg.Done()
		defer n.evalBusy.Store(false)
		start := time.Now()
		// Whatever the outcome, the time spent counts against the operator's daily budget.
		defer func() { n.idle.spend(time.Now(), time.Since(start)) }()
		// The operator can see in the node's log when idle work ran and how it ended (NIST AU-2, AU-3). The model
		// name is the node's own tag; outcomes are fixed tokens; no prompt or answer text is logged (CWE-532, CWE-117).
		log.Printf("self-training: eval of %q started (%d tasks)", name, len(work))
		end := func(ok bool, code, msg string, extra map[string]any) {
			outcome := "completed"
			if !ok {
				outcome = code + " / " + msg
			}
			log.Printf("self-training: eval of %q ended after %s: %s", name, time.Since(start).Round(time.Millisecond), outcome)
			n.result(cid, ok, code, msg, extra)
		}
		var outs []any
		for _, t := range work {
			if why := n.evalStop(true, start); why != "" {
				end(false, "aborted", why, nil)
				return
			}
			// SECURITY: a generate call on an unloaded model would make Ollama load it. If the model was unloaded
			// since the job started (unload_model, an operator, memory pressure) the eval stops instead. The check and
			// the call are not atomic; the window is one request, and the load would still be of an allowed model.
			if !n.evalModelLoaded(digest) {
				end(false, "aborted", "model_unloaded", nil)
				return
			}
			text, why, err := n.evalOne(name, t.prompt, maxTok, start)
			if why != "" {
				end(false, "aborted", why, nil)
				return
			}
			if err != nil {
				end(false, "unavailable", "backend unavailable", nil)
				return
			}
			outs = append(outs, map[string]any{"id": t.id, "text": text})
		}
		end(true, "", "", map[string]any{"eval": map[string]any{"model_digest": digest, "outputs": outs, "duration_ms": time.Since(start).Milliseconds()}})
	}()
}

// evalTaskTimeout bounds one eval generation, so a stalled backend cannot hold the idle worker (CWE-400).
// A variable so tests can shorten it.
var evalTaskTimeout = 120 * time.Second

// evalPreemptPoll is how often a running eval looks for real work or shutdown; far inside preempt_s (minimum 1 s).
const evalPreemptPoll = 100 * time.Millisecond

// evalOne runs one prompt and returns the trimmed, capped answer, or the reason it was stopped (evalStop), or the
// backend error. A watcher cancels the request itself, so stopping does not wait for the model's next token.
func (n *Node) evalOne(model, prompt string, maxTok int, started time.Time) (string, string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), evalTaskTimeout)
	defer cancel()
	var (
		mu      sync.Mutex
		preempt string // written by the watcher, read after the request ended; guarded by mu
	)
	done := make(chan struct{})
	defer close(done)
	go func() {
		tick := time.NewTicker(evalPreemptPoll)
		defer tick.Stop()
		every, lastFull := evalProbeEvery(n.Cfg.SelfTraining.PreemptS), time.Now()
		for {
			select {
			case <-done:
				return
			case <-tick.C:
				full := time.Since(lastFull) >= every
				if full {
					lastFull = time.Now()
				}
				if w := n.evalStop(full, started); w != "" {
					mu.Lock()
					preempt = w
					mu.Unlock()
					cancel()
					return
				}
			}
		}
	}()
	var b strings.Builder
	err := n.Ol.GenerateCtx(ctx, model, prompt, maxTok, func(ch map[string]any) bool {
		b.WriteString(str(ch, "response"))
		fin, _ := ch["done"].(bool)
		// SECURITY: stop reading once far more than the returned 400 bytes arrived (a backend ignoring num_predict).
		return !fin && b.Len() < 8*evalMaxAnswerBytes
	})
	mu.Lock()
	why := preempt
	mu.Unlock()
	if why != "" {
		return "", why, nil
	}
	if err != nil {
		return "", "", err
	}
	// The answer is model output: untrusted text. It is returned as data only, trimmed, valid UTF-8, capped.
	return capAnswer(b.String()), "", nil
}
