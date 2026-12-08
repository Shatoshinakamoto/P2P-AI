package main

// mission.go — `p2pai mission`: start and watch gateway missions (Autopilot and Auto Improve) from a terminal
// (owner goal G-19, CLI parity with the desktop and IDE agent loops).
//
// Purpose: the gateway's /v1/missions API (docs/api/gateway.md, docs/features/autopilot-and-auto-improve.md) had no
// CLI; this adds start, list, get, events (with --follow), dossier, pause, resume and stop.
//
// Inputs / trust boundaries: flags from the person who runs it; an acceptance file they name (JSON, read with a
// size cap); answers from the gateway (untrusted: printed with control characters removed unless --json).
//
// Security controls:
//   - CWE-22 / CWE-74: a mission id must match ^msn_[0-9a-f]{16}$ before it is put in a path, so an argument can
//     never change the request path; project ids are only sent in the JSON body.
//   - CWE-20: numbers are parsed as whole numbers and checked >= 0 here; the gateway enforces its own caps.
//   - CWE-400: the acceptance file is capped at 64 KiB; --follow polls at a fixed 2 s pace and stops on a terminal
//     state, on Ctrl-C, or after --follow-max (default 24 h).
//   - CWE-150: event text, goals and reasons are printed through sanitize (no terminal escapes).
//   - The key is never printed; authorization is the gateway's (editor role, GATEWAY_EXEC for Autopilot).
//
// Dependencies: the Go standard library and ../../p2pai (Client.Raw, a clean "/v1/..." path only).

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"time"
)

// missionIDRe is the gateway's mission id form (missions.go).
var missionIDRe = regexp.MustCompile(`^msn_[0-9a-f]{16}$`)

const (
	maxAcceptanceFile = 64 << 10
	missionPollEvery  = 2 * time.Second
)

const missionUsage = `mission: start, list, get ID, events ID [--after N] [--follow], dossier ID, pause ID, resume ID, stop ID
  mission start -p PROJECT -m MODEL --goal TEXT [--kind autopilot|improve] [--acceptance FILE.json]
                [--max-cycles N] [--max-hours N] [--max-minutes N] [--interval-s N] [--follow]`

func (c *cli) mission(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return usagef("%s", missionUsage)
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "start":
		return c.missionStart(ctx, rest)
	case "list":
		if len(rest) != 0 {
			return usagef("mission list takes no arguments")
		}
		out, err := c.client.Raw(ctx, http.MethodGet, "/v1/missions", nil, nil)
		if err != nil {
			return err
		}
		if c.json {
			return c.printJSON(out)
		}
		data, _ := out["data"].([]any)
		for _, d := range data {
			m, _ := d.(map[string]any)
			fmt.Fprintf(c.out, "%s\t%s\t%s\t%s\n", str(m["id"]), str(m["kind"]), str(m["state"]), str(m["goal"]))
		}
		return nil
	case "get", "dossier":
		id, err := missionArg(sub, rest)
		if err != nil {
			return err
		}
		p := "/v1/missions/" + id
		if sub == "dossier" {
			p += "/dossier"
		}
		out, err := c.client.Raw(ctx, http.MethodGet, p, nil, nil)
		if err != nil {
			return err
		}
		return c.printJSON(out)
	case "pause", "resume", "stop":
		id, err := missionArg(sub, rest)
		if err != nil {
			return err
		}
		out, err := c.client.Raw(ctx, http.MethodPost, "/v1/missions/"+id+"/"+sub, nil, map[string]any{})
		if err != nil {
			return err
		}
		if c.json {
			return c.printJSON(out)
		}
		fmt.Fprintf(c.out, "%s\t%s\n", id, str(out["state"]))
		return nil
	case "events":
		if len(rest) == 0 {
			return usagef("mission events: usage: p2pai mission events ID [--after N] [--follow]")
		}
		id := rest[0]
		if !missionIDRe.MatchString(id) {
			return usagef("mission events: the id must look like msn_ and 16 hex digits")
		}
		fs := flag.NewFlagSet("mission events", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		after := fs.Int("after", 0, "")
		follow := fs.Bool("follow", false, "")
		followMax := fs.Duration("follow-max", 24*time.Hour, "")
		if err := fs.Parse(rest[1:]); err != nil || fs.NArg() != 0 || *after < 0 {
			return usagef("mission events: usage: p2pai mission events ID [--after N] [--follow] [--follow-max DUR]")
		}
		return c.missionEvents(ctx, id, *after, *follow, *followMax)
	default:
		return usagef("mission: unknown subcommand %q\n%s", sanitize(sub), missionUsage)
	}
}

// missionArg checks that exactly one valid mission id was given.
func missionArg(sub string, rest []string) (string, error) {
	if len(rest) != 1 || !missionIDRe.MatchString(rest[0]) {
		return "", usagef("mission %s: usage: p2pai mission %s ID (msn_ and 16 hex digits)", sub, sub)
	}
	return rest[0], nil
}

func (c *cli) missionStart(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("mission start", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	project := fs.String("p", "", "")
	fs.StringVar(project, "project", "", "")
	model := fs.String("m", "", "")
	fs.StringVar(model, "model", "", "")
	goal := fs.String("goal", "", "")
	kind := fs.String("kind", "autopilot", "")
	acceptance := fs.String("acceptance", "", "")
	follow := fs.Bool("follow", false, "")
	nums := map[string]*int{}
	for _, n := range []string{"max-cycles", "max-hours", "max-minutes", "interval-s"} {
		nums[n] = fs.Int(n, 0, "")
	}
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return usagef("%s", missionUsage)
	}
	if *project == "" || *model == "" || *goal == "" {
		return usagef("mission start needs -p PROJECT, -m MODEL and --goal TEXT")
	}
	if *kind != "autopilot" && *kind != "improve" {
		return usagef("mission start: --kind must be autopilot or improve")
	}
	body := map[string]any{"project_id": *project, "model": *model, "goal": *goal, "kind": *kind}
	for flagName, v := range nums {
		if *v < 0 {
			return usagef("mission start: --%s must be a whole number of at least 0", flagName)
		}
		if *v > 0 {
			body[map[string]string{"max-cycles": "max_cycles", "max-hours": "max_hours", "max-minutes": "max_minutes",
				"interval-s": "interval_s"}[flagName]] = *v
		}
	}
	if *acceptance != "" {
		if *kind != "autopilot" {
			return usagef("mission start: --acceptance is for autopilot missions only")
		}
		checks, err := readAcceptance(*acceptance)
		if err != nil {
			return err
		}
		body["acceptance"] = checks
	}
	out, err := c.client.Raw(ctx, http.MethodPost, "/v1/missions", nil, body)
	if err != nil {
		return err
	}
	id := str(out["id"])
	if c.json && !*follow {
		return c.printJSON(out)
	}
	fmt.Fprintln(c.out, id)
	if *follow && missionIDRe.MatchString(id) {
		return c.missionEvents(ctx, id, 0, true, 24*time.Hour)
	}
	return nil
}

// readAcceptance reads an acceptance file: a JSON array of checks (or {"acceptance": [...]}), at most 64 KiB.
// The gateway validates each check (parseAcceptance); this only refuses what is not JSON.
func readAcceptance(path string) (any, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, usagef("mission start: cannot open the acceptance file")
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxAcceptanceFile+1))
	if err != nil {
		return nil, usagef("mission start: cannot read the acceptance file")
	}
	if len(b) > maxAcceptanceFile {
		return nil, usagef("mission start: the acceptance file is larger than 64 KiB")
	}
	var v any
	if json.Unmarshal(b, &v) != nil {
		return nil, usagef("mission start: the acceptance file is not JSON")
	}
	if m, ok := v.(map[string]any); ok {
		v = m["acceptance"]
	}
	if _, ok := v.([]any); !ok {
		return nil, usagef("mission start: the acceptance file must hold a JSON array of checks")
	}
	return v, nil
}

// missionEvents prints a mission's events after seq; with follow it keeps polling until the mission is stopped or
// completed, ctx ends, or limit passes.
func (c *cli) missionEvents(ctx context.Context, id string, after int, follow bool, limit time.Duration) error {
	deadline := time.Now().Add(limit)
	for {
		out, err := c.client.Raw(ctx, http.MethodGet, "/v1/missions/"+id+"/events", url.Values{"after": {strconv.Itoa(after)}}, nil)
		if err != nil {
			return err
		}
		data, _ := out["data"].([]any)
		for _, d := range data {
			e, _ := d.(map[string]any)
			if c.json {
				b, _ := json.Marshal(e)
				fmt.Fprintln(c.out, string(b))
			} else {
				at := time.Unix(int64(num(e["at"])), 0).UTC().Format(time.RFC3339)
				fmt.Fprintf(c.out, "%d\t%s\t%s\t%s\n", int(num(e["seq"])), at, str(e["type"]), str(e["text"]))
			}
			if s := int(num(e["seq"])); s > after {
				after = s
			}
		}
		if out["chain_ok"] == false {
			fmt.Fprintln(c.errw, "p2pai: WARNING: the mission's event chain does not verify (log edited?)")
		}
		if !follow {
			return nil
		}
		m, err := c.client.Raw(ctx, http.MethodGet, "/v1/missions/"+id, nil, nil)
		if err != nil {
			return err
		}
		if st := str(m["state"]); st == "stopped" || st == "completed" {
			fmt.Fprintf(c.errw, "p2pai: mission %s %s\n", id, st)
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("mission %s still running after --follow-max", id)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(missionPollEvery):
		}
	}
}

// str prints a gateway value safely (CWE-150).
func str(v any) string {
	s, _ := v.(string)
	return sanitize(s)
}

func num(v any) float64 {
	f, _ := v.(float64)
	return f
}
