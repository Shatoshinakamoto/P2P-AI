# Auto-approve guard list (`missions_approve_guard.go`)

**What it is.** The deny-list in front of Autopilot's EXPERIMENTAL Auto-approve. It lives in code (`P2P-AI-Gateways/Go/internal/gateway/missions_approve_guard.go`), not in a data file, so a change goes through review and tests. The gateway reads it each time an Auto-approve mission has a waiting call. A call that matches is **held**: not approved by the gateway, not rejected either. A person approves or rejects it in the web app, exactly as without Auto-approve.

**Why.** Auto-approve removes the human review of a model's changes. That is acceptable for ordinary source files, whose effect stays inside the sandbox until someone merges them. It is not acceptable where one write runs code outside the sandbox (CI workflows, Git hooks) or stores or leaks a credential. The idea follows branch protection, CODEOWNERS and push protection for secrets. Standards: OWASP LLM06 (excessive agency), NIST SP 800-53 AC-3, AC-6, CM-5, CWE-798, CWE-522.

## Format

Two fixed lists, matched on the waiting call's arguments. Paths are compared case-insensitively, with `\` treated as `/`, on the arguments `path`, `from` and `to`, and on every file named inside the `patch` argument of `apply_patch` (added 2026-11-11 with that tool; a patch that cannot be read is held). Content patterns are Go regular expressions (RE2, linear time) on `text`, `new_text`, `content` and `patch`. The reason given in events and logs is a fixed text; it never contains the matched content.

## Protected paths

| Entry | Matches | Why it is there | Requested by | Added |
| --- | --- | --- | --- | --- |
| `.github/`, `.gitlab/`, `.circleci/`, `.buildkite/`, `.woodpecker/` (any directory level) | CI and automation configuration | A workflow file runs with repository secrets outside the sandbox | Pheonix (enterprise-grade Autopilot), this thread | 2026-11-11 |
| `.gitlab-ci.yml`, `Jenkinsfile`, `azure-pipelines.yml`, `.travis.yml`, `bitbucket-pipelines.yml` | CI pipeline files by name | Same as above | same | 2026-11-11 |
| `.git/`, `.hg/`, `.svn/`, `.gitmodules`, `.gitattributes` | Version control internals | Hooks and filters execute code; submodules pull foreign code | same | 2026-11-11 |
| `.ssh/`, `.aws/`, `.gnupg/`, `.kube/`, `.docker/`, `secrets/`, `.secrets/` | Credential stores | Hold or configure credentials | same | 2026-11-11 |
| `.npmrc`, `.pypirc`, `.netrc`, `credentials`, `id_rsa`, `id_dsa`, `id_ecdsa`, `id_ed25519`, `cosign.key` | Credential files by name | Registry tokens and private keys | same | 2026-11-11 |
| `.env`, `.env.*` | Environment files | Usually hold secrets (the repo once had a committed `.env`) | same | 2026-11-11 |
| `*.pem`, `*.key`, `*.p12`, `*.pfx`, `*.jks`, `*.kdbx`, `*.keystore` | Key and certificate stores | Private key material | same | 2026-11-11 |

## Credential patterns in written content

| Entry | Why | Added |
| --- | --- | --- |
| `-----BEGIN ... PRIVATE KEY-----` | PEM private key block | 2026-11-11 |
| `AKIA` + 16 upper-case letters or digits | AWS access key id | 2026-11-11 |
| `ghp_`, `gho_`, `ghu_`, `ghs_`, `ghr_` + 36 or more characters; `github_pat_` + 22 or more | GitHub tokens | 2026-11-11 |
| `xoxa-`, `xoxb-`, `xoxp-`, `xoxr-`, `xoxs-` + 10 or more characters | Slack tokens | 2026-11-11 |
| `sk-`, `sk-ant-`, `sk-proj-` + 32 or more characters | Model provider API keys | 2026-11-11 |
| `AIza` + 35 characters | Google API key | 2026-11-11 |
| Three base64url parts starting `eyJ` | JSON Web Token | 2026-11-11 |

All were requested by the same ask as the paths above. The patterns are chosen for a very low false-positive rate; they are not a full secret scanner. Keep gitleaks or a similar scanner in pre-commit and CI.

## Changing the list

1. Edit the lists in `missions_approve_guard.go` and add a case to `missions_approve_guard_test.go` (a held example and an ordinary one that must stay free).
2. Add a row here with the reason, who asked and the date.
3. The project owner approves the pull request. Removing an entry is a security-relevant change and gets a `docs/SECURITY-LOG.md` entry.

## Risks of getting it wrong

- **Too narrow:** a model, or text injected into a file it read, gets a CI workflow or a hook written with no review. Under Auto-approve nothing else stops that.
- **Too broad:** missions stall waiting for a person on ordinary files, and operators switch the guard off. Prefer exact names over wide globs.
- **Off (`GATEWAY_AUTOPILOT_AUTO_APPROVE_GUARD=false`):** INSECURE - DEV ONLY. Only for throw-away stacks with no real credentials or CI.
- **Not covered:** commands (`run_command`, `run_tests`) are still auto-approved, because they run in the sandbox without network. A command could still write a protected path inside the node copy; the copy is not pushed anywhere by Autopilot. Dependency manifests and Dockerfiles are not protected, since ordinary coding tasks change them.
