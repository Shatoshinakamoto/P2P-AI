// Command engine-replay replays a request trace against a described fleet and compares engine routing off with
// auto, plus an EV-1 threshold proposal checked on a held-out tail (NR-14; internal/gateway/engine_replay.go).
//
// Usage:
//
//	engine-replay -trace shadow.jsonl -fleet fleet.json [-json]
//
// The trace is the file GATEWAY_ENGINE_SHADOW_FILE writes (or hand-made JSONL in the same shape); the fleet file
// lists nodes with pool, slots and measured speeds. Exit codes: 0 report printed, 1 bad input, 2 bad flags.
//
// Security: reads two local files only, both size- and range-checked by the parser (CWE-20, CWE-400); makes no
// network calls and writes nothing; the output is a proposal for a person to review, never applied (ADR-022).
// Dependencies: the gateway module only.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/p2p-network-gpu/p2p-ai-gateway/internal/gateway"
)

func main() {
	tracePath := flag.String("trace", "", "JSONL trace (GATEWAY_ENGINE_SHADOW_FILE output)")
	fleetPath := flag.String("fleet", "", "fleet JSON: nodes with pool, slots, measured speeds")
	asJSON := flag.Bool("json", false, "print the report as JSON")
	flag.Parse()
	if *tracePath == "" || *fleetPath == "" {
		fmt.Fprintln(os.Stderr, "usage: engine-replay -trace FILE -fleet FILE [-json]")
		os.Exit(2)
	}
	tf, err := os.Open(*tracePath)
	if err != nil {
		fail(err)
	}
	defer tf.Close()
	ff, err := os.Open(*fleetPath)
	if err != nil {
		fail(err)
	}
	defer ff.Close()
	trace, err := gateway.ParseReplayTrace(tf)
	if err != nil {
		fail(err)
	}
	fleet, err := gateway.ParseReplayFleet(ff)
	if err != nil {
		fail(err)
	}
	rep := gateway.RunEngineReplay(trace, fleet)
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(rep)
		return
	}
	fmt.Printf("model: %s\n", rep.Model)
	for _, r := range []gateway.ReplayResult{rep.Off, rep.Auto, rep.Fit} {
		line(r)
	}
	if len(rep.Holdout) > 0 {
		fmt.Println("held-out tail:")
		for _, r := range rep.Holdout {
			line(r)
		}
		if rep.Proposal != nil {
			line(*rep.Proposal)
		}
	}
	fmt.Printf("verdict: %s\n", rep.Verdict)
}

func line(r gateway.ReplayResult) {
	fmt.Printf("  %-8s n=%d wait p50/p95 %.0f/%.0f ms  latency p50/p95/mean %.0f/%.0f/%.0f ms  heavy on NEXUS %.0f%%  light on Ollama %.0f%%\n",
		r.Policy, r.Requests, r.WaitP50Ms, r.WaitP95Ms, r.LatencyP50Ms, r.LatencyP95Ms, r.LatencyMeanMs,
		100*r.HeavyOnNexus, 100*r.LightOnOllama)
}

// fail prints the error (input problems only; no secrets are read) and exits 1.
func fail(err error) {
	fmt.Fprintln(os.Stderr, "engine-replay:", err)
	os.Exit(1)
}
