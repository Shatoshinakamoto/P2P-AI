package node

// modelwork.go — runs load_model and unload_model off the heartbeat loop (NODE-SPEC section 3.2, "Model commands").
//
// Why: a load_model that pulls a model can download for many minutes, and even loading a large model into memory
// takes a while. Run inline, either one stopped the heartbeat loop, so the gateway marked the node stale and took it
// out of routing until the download ended. Now Cycle only queues a verified model command; one background worker
// runs the queue in order while heartbeats go on.
//
// Inputs: commands that already passed HandleEnvelope (signature, TTL, replay, gateway id, public-network gate).
// Outputs: the same command_result as before, sent by the worker when the command ends.
// Trust boundary: none new. The policy check (allow-list, mode, model cap, memory, disk quota) still runs in
// HandleCommand, when the command's turn comes, so it sees the models the commands ahead of it loaded or unloaded.
//
// Security controls:
//   - bounded queue: at most maxModelQueue commands wait; more are refused with resource_exhausted (CWE-770, CWE-400);
//   - one model change at a time, in the order the gateway sent them (no racing pulls past the disk quota, CWE-362);
//   - no command starts once shutdown has begun, and a running pull stops at its next progress line with
//     unavailable / shutting down (NODE-SPEC 11);
//   - a model change counts as real work for idle-time self-training, so it blocks and preempts eval jobs.
// Dependencies: standard library only.

import "time"

// maxModelQueue bounds the model commands waiting behind the running one. The gateway queues at most a few per
// heartbeat; 8 leaves room for an unload-then-load pair per model slot.
const maxModelQueue = 8

// enqueueModel queues a verified load_model or unload_model for the model worker, starting the worker when none runs.
//
// Security: refuses with resource_exhausted when the queue is full (CWE-770) and with unavailable after shutdown
// began (NODE-SPEC 11); the command itself is checked by HandleCommand when it runs.
func (n *Node) enqueueModel(cmd map[string]any) {
	cid := str(cmd, "command_id")
	if n.stopping() {
		n.result(cid, false, "unavailable", "shutting down", nil)
		return
	}
	n.modelQMu.Lock()
	if len(n.modelQ) >= maxModelQueue {
		n.modelQMu.Unlock()
		n.result(cid, false, "resource_exhausted", "model queue full", nil)
		return
	}
	n.modelQ = append(n.modelQ, cmd)
	start := !n.modelBusy.Load()
	if start {
		n.modelBusy.Store(true)
		n.wg.Add(1) // Run(once) and tests wait for the worker; drain waits for it with a bound
	}
	n.modelQMu.Unlock()
	if start {
		go n.modelWorker()
	}
}

// modelWorker runs queued model commands one at a time and exits when the queue is empty.
// modelBusy stays true from the first queued command until the worker exits.
func (n *Node) modelWorker() {
	defer n.wg.Done()
	for {
		n.modelQMu.Lock()
		if len(n.modelQ) == 0 {
			n.modelBusy.Store(false)
			n.modelQMu.Unlock()
			return
		}
		cmd := n.modelQ[0]
		n.modelQ[0] = nil // drop the reference so the slice does not keep old commands alive
		n.modelQ = n.modelQ[1:]
		n.modelQMu.Unlock()
		if n.stopping() {
			// NODE-SPEC 11: once shutdown has begun no model change starts.
			n.result(str(cmd, "command_id"), false, "unavailable", "shutting down", nil)
			continue
		}
		n.HandleCommand(cmd)
	}
}

// waitModelIdle waits up to d for the model worker to finish; it reports whether it did.
func (n *Node) waitModelIdle(d time.Duration) bool {
	end := time.Now().Add(d)
	for n.modelBusy.Load() {
		if time.Now().After(end) {
			return false
		}
		time.Sleep(20 * time.Millisecond)
	}
	return true
}
