# test_matrix: the project's tests on every Linux environment

Added 2026-11-12 (toolkit `exec-sandbox` 0.3.0). Code: `P2P-AI-Gateways/Go/internal/gateway/test_matrix_tool.go`.
It builds item 10 of the [tool capability plan](tool-capability-plan.md) for Linux.

## 1. Overview

`run_tests` runs in one place: the sandbox runner next to the node that holds the project copy. Before this tool, a
model or client that wanted to know whether a project works on Debian, Ubuntu and UBI had no way to find out. It could
only say "tested on this one system".

`test_matrix {framework, cwd?}` runs the same fixed test step on every Linux distribution the network offers, and gives
**one result per environment**. It never merges them into one verdict. With the volunteer and peer-node stacks'
three dev-core images (`dev-core-debian12`, `dev-core-ubi9`, `dev-core-ubuntu2604`), one call answers for all three.

```json
{"object": "workspace.tool_result", "tool": "test_matrix", "toolkit": "exec-sandbox", "is_error": true,
 "untrusted": true, "verification": "self_reported", "base_version": 1,
 "structured": {
   "framework": "pytest", "version": 1, "copy_version": 1,
   "environments": [
     {"environment": "linux debian 12 amd64 (image p2p-sandbox)", "tree": "copy", "tested": true,
      "status": "succeeded", "exit_code": 0, "tests": {"passed": 3, "failed": 0, "...": "..."}, "stdout": "...", "stderr": ""},
     {"environment": "linux ubuntu 24.04 amd64 (image p2p-sandbox)", "tree": "version 1", "tested": true,
      "status": "failed", "exit_code": 1, "tests": {"passed": 2, "failed": 1, "...": "..."}, "stdout": "...", "stderr": ""},
     {"environment": "linux rhel", "tested": false, "reason": "busy"}
   ],
   "tested_on": ["linux debian 12 amd64 (image p2p-sandbox)", "linux ubuntu 24.04 amd64 (image p2p-sandbox)"],
   "not_tested_on": ["linux rhel"],
   "note": "Each environment ran the same test step on the same files. Report the result of each environment separately, ..."}}
```

## 2. How it works

```mermaid
sequenceDiagram
    participant C as Client or agent run
    participant G as Gateway
    participant A as Node holding the copy (distro A)
    participant B as Other node (distro B)
    C->>G: POST /v1/projects/{id}/workspace/tools/test_matrix {framework}
    G->>A: run_job on the copy (exactly run_tests)
    A-->>G: evidence + snapshot manifest
    alt copy tree == project version
        G->>B: run_job, inputs = version files by reference, grant for B only
        B->>G: GET /v1/node/files/{id} (grant)
        B-->>G: evidence
    else copy has changes, or project moved on
        Note over G: B listed as not tested (copy_has_changes / copy_not_current)
    end
    G-->>C: one entry per environment, tested_on, not_tested_on, note
```

1. **The copy's environment.** The tool runs `run_tests` on the copy, with every check `run_tests` has: the copy
   lock, the node choice, the Windows refusal, the concurrency slots and the deadline. Its entry is `"tree": "copy"`.
2. **Is the copy's tree the project's version?** The runner reports the SHA-256 manifest of the snapshot it got. The
   gateway compares it with the manifest of the version it copied, and checks that the project has no newer version.
   If either check fails, the other environments would test a different tree. So they are not run, and they are listed
   with `"tested": false` and a reason. They are never given an older tree under the copy's name.
3. **The other environments.** The gateway lists the Linux distributions of the attached runners, apart from the
   copy's own, that can take the job now: approved, live, at or above the call's trust level, serving the key's
   origin, taking inputs by reference, and with a probe-confirmed record. It takes one runner per distribution, at
   most three. Each gets a run job with the same step (argv, environment, working folder) and the version's files as
   **inputs by reference**, the mechanism of `POST /v1/runs` ([sandbox-runner.md](sandbox-runner.md)). No second
   copy is kept on any node. The jobs run in parallel, and each takes its own run and per-key concurrency slot.
4. **The answer.** Each entry has the environment line (OS family, distribution, version, architecture and image, as
   the runner reports it), the tree, `status`, `exit_code`, the test counts read from the output (`tests`, the parser
   of `run_tests`), and the first and last 2000 bytes of stdout and stderr. `tested_on` and `not_tested_on` list the
   environments. `is_error` is true when any tested environment did not succeed. The `note` tells the model to report
   each environment separately.

Reasons an environment was not tested (fixed codes):

| Reason | Meaning | What to do |
|---|---|---|
| `copy_has_changes` | the copy has changes that are not in a project version yet | commit them (`POST /v1/projects/{id}/workspace/sync/delta`), then call again |
| `copy_not_current` | the project has a newer version than the copy | copy the current version (`POST .../workspace/sync`), then call again |
| `no_files` / `too_large` | the version has no files, or more than one run job takes (256 files, the runner's input bytes, 8 MiB by default) | test that environment with its own copy |
| `path_not_portable` | a project path the runners' path rules refuse (characters outside the allow-list) | rename the file |
| `files_not_ready` | a file of the version is not released by the malware scan yet | wait and call again |
| `busy` | no free run slot, or every runner of that distribution has a job | call again |
| `no_eligible_node` | only runners below the call's trust level offer it | none: the files never go there |
| `unavailable` | no runner of that distribution can take the job now | call again later |
| `timeout` / `node_failed` / `cancelled` | the job did not finish in time, the node went away or answered wrongly, or the call was abandoned | call again |

In agent runs the tool counts as a test for the finish guard (like `run_tests`). The `dev-multi-os` bundle (0.2.0)
carries it in place of `run_tests`, because it runs `run_tests` on the copy too ([tool-bundles.md](tool-bundles.md)).

## 3. How it is secure

Threat model: the caller is a project editor with code execution allowed. Its arguments, the project's files and every
node's answer are untrusted. The new risk compared with `run_tests` is that project files go to more nodes.

| Control | How | Standard |
|---|---|---|
| Same gates as `run_tests` | the tool is in the sandbox tool table: `GATEWAY_EXEC`, `GATEWAY_WORKSPACE_TOOLS`, the editor role, per-call approval in agent runs, refused on a Windows copy | NIST AC-3, AC-6, CM-7 |
| Fixed command | the `run_tests` framework table: a fixed argv per framework, no shell, offline environment variables; `cwd` checked as a workspace path; unknown arguments refused | CWE-78, CWE-88, CWE-22, CWE-20 |
| Files reach only allowed nodes | a run job goes only to a peer at or above the call's trust level (`startRun`); a distribution served only by lower peers is not listed at all | NIST AC-4, SC-24 |
| Least privilege for the files | the grant names exactly the version's records, that one peer and the job's life, and is revoked when the job ends; the records are the project's released (scanned) files | CWE-639, CWE-613, NIST SI-3 |
| Linux only | jobs carry `requirements {"os": "linux"}`, so a Windows runner never gets the POSIX step | NIST CM-7 |
| Bounded | at most three other environments; the call's deadline; each job takes a run slot and a per-key slot or is reported busy; output cut to a head and a tail | CWE-400, CWE-770, NIST SC-5 |
| Honest results | every entry names its environment and its tree; untrusted and `self_reported`; no merged verdict; environments that could not test the tree are listed with the reason | OWASP LLM09, CWE-345 |
| No identity leak | no peer id, node name or address in the answer; the log line has the key, the project and counts | CWE-200, CWE-532, NIST AU-3 |

What the environment line proves: the probe confirms a runner's OS family and architecture. The distribution name and
version are the runner's own report (`probe.go`), so the line is self-reported like the rest of the evidence.

## 4. How to use it

Prerequisites on the gateway: `GATEWAY_WORKSPACE_SYNC=true`, `GATEWAY_WORKSPACE_TOOLS=true` and `GATEWAY_EXEC` for the
key. On the network: Go nodes whose sandbox runners use different Linux images, for example the peer node's three-OS
layout (`setup.sh --sandbox dev-core-debian12,dev-core-ubi9,dev-core-ubuntu2604`,
[peer-node-compose.md](../configuration/peer-node-compose.md)).

```bash
# Copy the project's current version to a node, then test it on every Linux environment.
curl -sS --cacert ca.pem -H "Authorization: Bearer $KEY" -X POST "$GW/v1/projects/$PID/workspace/sync"
curl -sS --cacert ca.pem -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' \
  -X POST "$GW/v1/projects/$PID/workspace/tools/test_matrix" \
  -d '{"arguments": {"framework": "pytest"}, "timeout_ms": 120000}'

# A sub-folder, Go tests
curl -sS ... -d '{"arguments": {"framework": "go", "cwd": "service"}}'

# In an agent run: name the tool, or use the dev-multi-os bundle
curl -sS ... -X POST "$GW/v1/agents/runs" \
  -d '{"project_id": "'$PID'", "model": "qwen2.5-coder:7b", "bundle": "dev-multi-os",
       "messages": [{"role": "user", "content": "Do the tests pass on every Linux environment?"}]}'
```

After an agent run changed the copy, the other environments are listed as `copy_has_changes`. Collect the changes with
`POST /v1/projects/{id}/workspace/sync/delta` (editor), then call `test_matrix` again.

## 5. Dependencies

Go standard library only. No new package. The runners, nodes and images are the existing ones.

## 6. Limitations and known risks

- **Linux only.** The Windows runner of the optional Windows VM is not in the matrix: the test step is POSIX. A
  Windows case needs PowerShell builds of the frameworks (later). macOS does not exist on the network (see
  [agent-runs.md](agent-runs.md), "macOS runs are a Linux baseline").
- **One environment per distribution.** Debian 12 and Debian 13 count as one (`debian`). The copy's distribution is
  never tested twice.
- **The copy's changes are tested only on the copy.** Until they are committed, the other environments do not run.
  Sending a patch to the other runners is a later step.
- **Size.** The other environments get the version's files as job inputs: at most 256 files and the runner's input
  budget (8 MiB by default). Larger projects are `too_large` there.
- **Self-reported results.** Like every sandbox result, a node could lie about its output. The trust level limits which
  nodes see the files, not what they answer.
- **Time.** The copy's run comes first, then the others in parallel: up to about twice the call's deadline in all.

## 7. Troubleshooting

| Symptom | Cause and fix |
|---|---|
| only the copy's environment, note "no other Linux environment exists" | no other Linux runner of another distribution is attached, approved, probed and at the call's trust level; check `GET /v1/peers/capabilities` |
| other environments `copy_has_changes` | the copy was changed (write tools, an agent run); commit with `.../workspace/sync/delta` or copy the version again |
| `busy` | the runners have jobs or the run slots (`GATEWAY_RUN_MAX_CONCURRENT`, `GATEWAY_MAX_CONCURRENT_PER_KEY`) are full; call again |
| `exit_code` 1 with `No module named pytest` in one environment | that image has no pytest (the base `p2p-ai/sandbox:dev` image, for example); use a dev-core image there |
| 409 on a Windows copy | `test_matrix` is a Linux tool; copy the project without `{"os": "windows"}` |
| an environment is missing right after the nodes attached | its runner's probe is still running; call again after a few seconds |

## 8. Test evidence

- Unit tests: `test_matrix_tool_test.go` (across distributions, failure in one environment, a changed copy, a single
  environment, trust levels, output cut), run with the whole Go gateway module:
  [2026-11-12_221858Z_gateway-go_9f955a7](../../HistoryTest/runs/2026-11-12_221858Z_gateway-go_9f955a7/RUN.md).
- Real stack (Go gateway, three Go nodes, three hardened runners on Debian 12, Ubuntu 24.04 and Alpine 3.22, TEST ONLY
  stand-in runner images): [2026-11-12_221441Z_test-matrix_7242993](../../HistoryTest/runs/2026-11-12_221441Z_test-matrix_7242993/RUN.md),
  20 of 20. The first run ([2026-11-12_221425Z_test-matrix_ff0c1eb](../../HistoryTest/runs/2026-11-12_221425Z_test-matrix_ff0c1eb/RUN.md),
  16 of 20) failed on two harness faults, both fixed.
- Not run yet: the release dev-core images (`dev-core-ubi9` in particular), which cannot be built in the cloud
  container (their pip step does not pass its TLS proxy). The next check is the same script with its default images on
  a Linux host that has them.
