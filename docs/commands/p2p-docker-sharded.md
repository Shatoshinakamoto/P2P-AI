# Two-container sharded inference test (`scripts/p2p.py docker-sharded`)

## Purpose
Runs the distributed (layer-sharded) runtime with a real model the way a deployment runs it, on one Docker host:

```mermaid
flowchart LR
  I[shard-init] -- "admin key: GET plan key, POST /v1/admin/plans" --> G[gateway: signs plans]
  I -- "certs, seeds, trust files, plans" --> V[(per-node volumes)]
  H["head-check: p2p_stage_head, stage 0, layers 0-11"] -- "mTLS 1.3, signed frames" --> T["tail: p2p_stage_worker, stage 1, layers 12-23"]
  V --> H
  V --> T
```

* The Go gateway signs execution plans (`POST /v1/admin/plans`, [features/gateway-plan-signing.md](../features/gateway-plan-signing.md)).
* [`p2p_stage_head`](p2p-stage-head.md) runs stage 0 in one container and [`p2p_stage_worker`](p2p-stage-worker.md) runs stage 1 in another.
* The two talk over mutual TLS 1.3 on an internal Docker network.
* The model is the pinned Qwen2.5-0.5B-Instruct Q4_0 GGUF file (revision `9217f5db…`, SHA-256 `7671c0c3…daf6ed`).

It is the first test of the head driver outside one process. It is still one host, not two machines.

Files:
* `deploy/Dockerfile.stage`, the stage images (built with llama.cpp);
* `deploy/sharded/compose.yml`, the services ([configuration/sharded-compose.md](../configuration/sharded-compose.md));
* `deploy/sharded/shard_e2e.py`, the steps that run inside the containers;
* `scripts/p2p.py`, function `docker_sharded`, the runner described here.

## Synopsis
```
python scripts/p2p.py docker-sharded [--keep] [--net-prefix A.B.C] [--report FILE] [--logs DIR]
bash scripts/p2p.sh docker-sharded [--keep] [--net-prefix A.B.C] [--report FILE] [--logs DIR]     # Linux/macOS wrapper
```

## Privileges
* Needs a user who can run Docker, which on Linux means membership in the `docker` group (root-equivalent) or rootless Docker or Podman.
* Every container runs as UID 10001 with all capabilities dropped, `no-new-privileges` and a read-only root filesystem. Nothing needs root inside a container.
* The first run needs internet access for the image build (Ubuntu packages and the pinned llama.cpp, zstd, lz4 and libsodium tarballs) and for the model download (about 430 MB from huggingface.co).

## Options

| Option | Type | Default | Allowed values | What it does and its security effect |
|---|---|---|---|---|
| `--net-prefix` | three IPv4 octets | `10.213.77` | `A.B.C`, each 0-255 | The internal test network is `A.B.C.0/24`. Gateway `.5`, head `.10`, tail `.11`, setup `.20`. Change it only if that range is already used on your host. The value is allow-list checked because it becomes container addresses and the tail certificate's IP SAN (CWE-20). |
| `--keep` | flag | off | | Leave the containers and the per-run volumes in place for inspection. Those volumes hold test keys and seeds. The runner prints the `down` command to remove them. |
| `--report` | file path | none | a file in an existing directory, not a symbolic link | Write a JSON test report: commit, host, Docker, the pinned model, every step and the four log checks, with the admin key redacted. See [p2p-test-report.md](p2p-test-report.md). |
| `--logs` | directory path | none | a directory, not a symbolic link | Save the gateway, head, tail and setup logs to `DIR/<project>.log` before cleanup, owner-only. See [p2p-test-report.md](p2p-test-report.md). |
| `--help`, `-h` | flag | | | Print usage and exit 0. |

Environment variables read:

| Variable | Default | What it does |
|---|---|---|
| `SHARD_MODEL_URL` | the pinned huggingface.co URL | Optional `https://` mirror for the model download. The SHA-256 pin is fixed in `shard_e2e.py` and always checked, so a mirror cannot change the model. |
| `SHARD_ADMIN_KEY`, `SHARD_NET_PREFIX` | | Ignored from your environment. The runner writes its own values to the per-run env file, so an ambient value cannot leak in. |

Exit codes:
* `0`: every step and check passed.
* `2`: a bad option.
* Anything else is the exit code of the first failing step. A check that fails is reported as 1.

## What it does, in order
1. **Per-run project and admin key.** The runner picks a random Compose project name (`p2p-ai-shard-<hex>`) and a random gateway admin key. The key goes into an owner-only temporary env file (`secure_temp_file`, an ACL on Windows), never onto the command line.
2. **Check and build.**
   * `docker compose config` validates the file.
   * `docker volume create p2p-ai-shard-models` creates the model cache volume, which is kept between runs.
   * `docker compose build` builds three images:
     * the gateway;
     * `stage` (the two stage binaries only);
     * `tools` (stage plus OpenSSL, Python and the test binaries).

   The build compiles llama.cpp at its pinned commit and runs the runtime's ctest. The image is not produced if a test fails.
3. **`model-init`** downloads the model into the cache once and checks its SHA-256 on every run.
   * A cached file that does not match is replaced.
   * Redirects must stay on HTTPS.
   * The download is capped at 1 GiB.
4. **`gateway`** starts. It has plan signing on (`GATEWAY_PLAN_KEY_FILE`) and no published port.
5. **`shard-init`** prepares everything for this run:
   * creates a disposable P-256 CA. Its key exists only on the setup container's tmpfs and is deleted when this step ends;
   * issues node certificates whose URI SAN is the SPIFFE ID `spiffe://p2p-ai-shard.test/peer/<peer id>`, with an IP SAN for each node and EKU server and client; both stages pin that trust domain (`--trust-domain`);
   * creates the two identity seeds (32 bytes from the OS CSPRNG, mode 0600);
   * reads the gateway's plan key and writes each node's trust file (the gateway plus the other node);
   * asks the gateway to sign three plans: `plan-1` and `plan-2` for the real model, and `plan-wrong-model` for another digest.
6. **`tail`** starts `p2p_stage_worker`. The runner waits up to 10 minutes for its `event=listening` line, which comes after the model hash and the layer load.
7. **`head-check`** runs as the head and reports one `PASS` or `FAIL` line per check:
   * it waits for the tail's port;
   * `plan-1`: exit 0, text printed, token count reported, every token returned by the tail, prompt not in the head's log;
   * the same prompt through ordinary single-process llama.cpp (`infer_cli`, whole model): the sharded output must be identical;
   * `plan-1` again: refused (exit 1), because the tail's ledger has it (replay, CWE-294). The head prints `[PlanReplay]`, the reason the tail signed in its Error frame;
   * `plan-2` with one bit changed: refused by the head before any work (exit 2, `plan refused`);
   * `plan-wrong-model`: refused by the head (exit 2, `ModelNotAllowed`);
   * `plan-2` with the prompt on stdin: exit 0 and the same text as `plan-1`.
8. **`model-tests`** runs the runtime's own real-model tests with no network at all. Both count as failed if their real-model part was skipped.
   * `test_inference`: a whole-model smoke run.
   * `test_sharded`: two stages in one process, checked against the baseline, plus tamper cases.
9. **Log checks.**
   * The tail served exactly two sessions and logged a `PlanReplay` refusal.
   * The tail's log does not contain the prompt.
   * The gateway logged three `plan signed` audit lines.
10. **Clean-up**, unless `--keep` is given:
    * `docker compose down --volumes --remove-orphans` removes the containers, the network and every per-run volume (keys, seeds, plans, ledger);
    * the env file is deleted;
    * the model cache volume stays.

The last line is `SHARDED E2E: PASS` or `SHARDED E2E: FAIL (...)`.

## Examples
Basic run (Windows PowerShell or any shell with Python 3.10+):
```
python scripts/p2p.py docker-sharded
```
Another address range, and keep everything for a look at the logs:
```
python scripts/p2p.py docker-sharded --net-prefix 10.77.5 --keep
docker compose -p p2p-ai-shard-<hex> -f deploy/sharded/compose.yml --env-file <printed path> logs tail
```
Use a mirror for the model (the digest is still checked):
```
SHARD_MODEL_URL=https://mirror.example.org/qwen2.5-0.5b-instruct-q4_0.gguf python scripts/p2p.py docker-sharded
```
Remove the model cache when you no longer need it:
```
docker volume rm p2p-ai-shard-models
```

## Security notes
* **The gateway speaks plain HTTP here (INSECURE — DEV ONLY).** It is reached only on the internal `shard` network, which has no route off the host and no published port. Everywhere else use TLS (`P2P-AI-Gateways/docs/TLS.md`).
* **The admin key, seeds and private keys are never printed.**
  * The admin key is visible to `docker inspect` on the gateway container for the run's lifetime.
  * It is random per run and dies with the project.
* **Each node's private files are separate.** They live on that node's own volume, mounted read-only by that node only. The CA key is deleted after setup, so no further certificate can be issued for the test network.
* **Only `model-init` can reach the internet,** and only to fetch a file whose SHA-256 is pinned.
* **Every subprocess call is an argument list** (no shell, CWE-78).

## Limitations
* One Docker host. The stages are in separate network namespaces, but this is not yet the two-machine test that MASTER-TODO section 10 asks for.
* CPU only, two stages, the pinned Qwen2 model (the runtime also runs Qwen3 dense since 2026-11-17), greedy decoding, like the runtime itself.
* The first build compiles llama.cpp and can take 10 minutes or more. A slow machine may need a longer tail start; the runner waits 10 minutes.
* Comparing the output with `infer_cli` checks this prompt only (12 tokens). The stages use an f32 KV cache, so other prompts could differ in principle.
* It has not run yet: the cloud environment that wrote it cannot download llama.cpp or the model. Before the first run only these parts were checked:
  * the setup step against the real gateway binary on loopback addresses: certificates, seeds, trust files and three signed plans;
  * those certificates in a TLS 1.3 mutual handshake with `openssl s_server` / `s_client`, including a wrong-IP refusal;
  * the head's refusals of the tampered plan and the plan for another model, with the non-llama binaries;
  * the worker's acceptance of its files and flags;
  * `docker compose config`.

## Troubleshooting

| Symptom | Cause and fix |
|---|---|
| `Pool overlaps with other one on this host` | `10.213.77.0/24` is used by another network or VPN. Pass `--net-prefix` with a free range. |
| Build fails in `cmake` with a hash mismatch | A pinned tarball changed or was tampered with. Do not change the pin without reviewing the new source (CWE-494). |
| `model download failed` / `model digest mismatch` | No internet access, a proxy that rewrites the file, or a wrong mirror. The digest is fixed on purpose. |
| `The tail worker did not start listening.` | Read the printed tail log. `model load failed` means the file or digest is wrong; the identity seed and trust file errors are explained in [files/stage-worker-files.md](../files/stage-worker-files.md). |
| `FAIL sharded output equals the single-process baseline` | A numerics difference between the stage code and llama.cpp. Report it with both outputs, which the check prints. |
| `FAIL second use of plan-1 is refused (replay)` | The tail accepted a replayed plan. Treat it as a security bug. |
| `FAIL the head reports the tail's signed reason (PlanReplay)` | The replay was refused, but the head did not verify the tail's signed Error frame. Check that the head and the tail were built from the same commit (an older tail sends the unsigned form). |
| A step exits with code 137, or the tail log stops without an error | The container hit its memory cap (`mem_limit` 4g for the model services, 1g for the others; [configuration/sharded-compose.md](../configuration/sharded-compose.md)). Check `docker inspect --format '{{.State.OOMKilled}}'`. Raise the cap in an override file only for a larger model. |
