package node

// File: executor_sender.go
// Purpose: one sender per job for its token events (ADR-048 A1, built in Pass 9). The stream callback queues tokens
// and returns at once; a single goroutine per job sends whatever accumulated while its previous event was in flight.
// Before this, the callback itself made the synchronous POST every 8 tokens, so a job's token rate was capped at
// 8 tokens per gateway round trip (80 tok/s at 100 ms; docs/brainstorm/09 §1, docs/brainstorm/13 §1). Now the batch
// size follows decode rate × round trip by itself and the job streams at the model's rate.
//
// Inputs: tokens and tool calls from the backend stream (untrusted text, passed through unchanged as before).
// Outputs: "token" events through the executor's send function, in exactly the order they were produced.
//
// Security notes:
//   - Order and completeness: there is exactly one sender per job, so events never overlap or reorder, and retries
//     inside the send function keep order. result_sha256 and token_events in the completed event still prove the
//     gateway received the whole answer (CWE-354, NIST SI-7).
//   - Resource bounds: one token event carries at most maxBatchTokens tokens and (except for a single oversized
//     token, which is never split) maxBatchBytes bytes (CWE-770). The queue holds at most the job's tokens, which the
//     executor already caps with num_predict and the text builder already holds; one goroutine per running job,
//     ended by finish or abort on every path of Run (no leak).
//   - Cancel: abort drops queued tokens, so a cancelled or failed job sends no further token events after the one in
//     flight (same outcome as before, when unsent tokens were dropped).

import (
	"strings"
	"sync"
	"time"
)

// Bounds of one token event and the coalescing rule for a near-zero round trip.
const (
	// maxBatchTokens and maxBatchBytes bound one token event (the old code sent at most 8 tokens per event).
	// maxBatchBytes counts JSON-encoded bytes (encodedLen, an upper bound), so the event body stays under the
	// gateway's 64 KiB floor for node events even when every byte needs a \u escape.
	maxBatchTokens = 512
	maxBatchBytes  = 16 << 10
	// batchMin tokens are sent at once; fewer wait at most batchLinger for company. Without this, a gateway on the
	// same machine (round trip ≈ 0) would get one POST per token. The first token never waits (time to first token).
	batchMin    = 8
	batchLinger = 25 * time.Millisecond
)

// streamItem is one queued piece of a job's stream: a token, a reasoning ("thinking") piece, or a tool-call event.
type streamItem struct {
	text      string
	toolCalls []any
	// reasoning marks text as the model's thinking (PRV-23b Think, NODE-SPEC 3.3 "reasoning"): it travels in a token
	// event's "reasoning" field with an empty "token", so it never enters the answer text or result_sha256.
	reasoning bool
}

// jobSender sends one job's token events from its own goroutine.
type jobSender struct {
	send func(ev map[string]any)
	wake chan struct{} // capacity 1: "something changed"
	done chan struct{} // closed when the goroutine has ended

	mu        sync.Mutex
	queue     []streamItem
	queuedTok int       // text items in queue
	oldest    time.Time // when the oldest queued item was added
	firstSent bool
	closed    bool // finish or abort called: no more pushes
	aborted   bool // abort called: drop the queue

	sent int // events sent; written only by the goroutine, read after done
}

func newJobSender(send func(ev map[string]any)) *jobSender {
	s := &jobSender{send: send, wake: make(chan struct{}, 1), done: make(chan struct{})}
	go s.loop()
	return s
}

// token queues one token; toolCalls queues one tool-call event. Both return at once.
func (s *jobSender) token(tok string) { s.push(streamItem{text: tok}) }

func (s *jobSender) toolCalls(tc []any) { s.push(streamItem{toolCalls: tc}) }

// reasoningText queues a piece of the model's thinking (batched like tokens, sent as "reasoning").
func (s *jobSender) reasoningText(tok string) { s.push(streamItem{text: tok, reasoning: true}) }

func (s *jobSender) push(it streamItem) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	if len(s.queue) == 0 {
		s.oldest = time.Now()
	}
	s.queue = append(s.queue, it)
	if it.toolCalls == nil {
		s.queuedTok++
	}
	s.mu.Unlock()
	s.signal()
}

func (s *jobSender) signal() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// finish sends everything still queued, waits for the goroutine to end and returns the number of events sent.
func (s *jobSender) finish() int {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	s.signal()
	<-s.done
	return s.sent
}

// abort drops everything still queued, waits for an event in flight and the goroutine to end.
func (s *jobSender) abort() int {
	s.mu.Lock()
	s.closed, s.aborted = true, true
	s.queue, s.queuedTok = nil, 0
	s.mu.Unlock()
	s.signal()
	<-s.done
	return s.sent
}

func (s *jobSender) loop() {
	defer close(s.done)
	timer := time.NewTimer(time.Hour)
	timer.Stop()
	for {
		s.mu.Lock()
		if s.aborted || (s.closed && len(s.queue) == 0) {
			s.mu.Unlock()
			return
		}
		batch, wait := s.takeLocked(time.Now())
		s.mu.Unlock()
		if len(batch) > 0 {
			for _, ev := range batch {
				s.send(ev)
				s.sent++
				if s.isAborted() {
					return
				}
			}
			continue
		}
		if wait <= 0 {
			<-s.wake
			continue
		}
		timer.Reset(wait) // Go 1.23+ timers: Reset after Stop never delivers a stale tick
		select {
		case <-s.wake:
		case <-timer.C:
		}
		timer.Stop()
	}
}

func (s *jobSender) isAborted() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.aborted
}

// takeLocked returns the events to send now (the whole queue, split at tool calls and at the batch bounds) or, when
// nothing is due yet, how long to wait (0 = until woken). Caller holds s.mu.
func (s *jobSender) takeLocked(now time.Time) ([]map[string]any, time.Duration) {
	if len(s.queue) == 0 {
		return nil, 0
	}
	hasTool := s.queuedTok < len(s.queue)
	due := s.closed || !s.firstSent || hasTool || s.queuedTok >= batchMin || now.Sub(s.oldest) >= batchLinger
	if !due {
		return nil, batchLinger - now.Sub(s.oldest)
	}
	var out []map[string]any
	var sb strings.Builder
	n, enc := 0, 0
	inReasoning := false // what the builder holds: answer text or reasoning text (never both in one event)
	emit := func() {
		if n > 0 {
			if inReasoning {
				out = append(out, map[string]any{"type": "token", "token": "", "reasoning": sb.String()})
			} else {
				out = append(out, map[string]any{"type": "token", "token": sb.String()})
			}
			sb.Reset()
			n, enc = 0, 0
		}
	}
	for _, it := range s.queue {
		if it.toolCalls != nil {
			emit()
			out = append(out, map[string]any{"type": "token", "token": "", "tool_calls": it.toolCalls})
			continue
		}
		if it.reasoning != inReasoning {
			emit()
			inReasoning = it.reasoning
		}
		l := encodedLen(it.text)
		if n > 0 && (n >= maxBatchTokens || enc+l > maxBatchBytes) {
			emit()
		}
		sb.WriteString(it.text)
		n++
		enc += l
	}
	emit()
	s.queue, s.queuedTok = s.queue[:0], 0
	s.firstSent = true
	return out, 0
}

// encodedLen is an upper bound on the bytes s takes inside a JSON string: printable ASCII 1, a quote or backslash 2,
// and 6 for every other byte (a control character, <, > and & become \u00XX in Go; a non-ASCII byte is counted as if
// it were an invalid byte replaced by \ufffd). Exact for ASCII; over-counts valid UTF-8, which only makes a batch of
// non-Latin text smaller (CWE-770: the event size bound holds for any token bytes).
func encodedLen(s string) int {
	n := 0
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '"' || c == '\\':
			n += 2
		case c >= 0x20 && c < 0x7f && c != '<' && c != '>' && c != '&':
			n++
		default:
			n += 6
		}
	}
	return n
}
