# Tutorials: index

**Start with the two guides at the repository root.** [tutorial.md](../../tutorial.md) is the setup and usage tutorial,
from a first run to a first code change. [dockers.md](../../dockers.md) covers every Docker setup. The pages below are the
longer guides those two link to. They were written 2026-11-09 at the maintainer's request (Pheonix). Every command was
taken from the scripts and Compose files in this repository; when a guide and the script disagree, the script wins and
the guide is a bug (please open an issue).

| I want to... | Guide |
|---|---|
| Set up a machine so I can compile, test and change the code (contributors) | [contributor-setup.md](contributor-setup.md) |
| Build, run and test one project in one language (Go, Python, Rust, TypeScript, C++, web) in the development space | [language-dev-guide.md](language-dev-guide.md) |
| Run every Docker layout: dev stack, real Ollama, peer node, peer gateway, everything bundle, sandboxes, federation, test suites | [dockers.md](../../dockers.md) (moved from `docker-environments.md`) |
| Run a real Ollama in Docker on an NVIDIA or AMD GPU (and avoid clashing with an Ollama outside Docker) | [gpu-ollama.md](gpu-ollama.md) |
| Use the Ollama installed on my Windows PC (AMD GPU) from Docker, with a security proxy | [host-ollama-amd.md](host-ollama-amd.md) |
| Run the decentralized gateway and its web app, attach an original node, join a Go hub, use discovery | [decentralized-quickstart.md](decentralized-quickstart.md) |
| Download a signed release, check it, and run it as a service (end users) | [run-signed-release.md](run-signed-release.md) |
| Produce a signed release (maintainers) | [../features/release-process.md](../features/release-process.md) |

The older beginner and developer tutorials (`docs/tutorials-quickstart.md`, `docs/tutorials.md`,
`docs/BEGINNERS_GUIDE.md`) moved into [tutorial.md](../../tutorial.md) on 2026-11-12. Terms: [../glossary.md](../glossary.md).

## Which path am I on?

```mermaid
flowchart TD
  A[What do you have?] -->|a computer with a GPU or CPU to lend| B[Peer node: run-signed-release.md section 5]
  A -->|a server to run a network| C[Peer gateway: run-signed-release.md section 6]
  A -->|one machine, want to try everything| D[Everything bundle: run-signed-release.md section 7]
  A -->|I want to change the code| E[contributor-setup.md, then language-dev-guide.md]
  A -->|I want to test the Docker layouts| F[dockers.md at the repository root]
```

## Security notes that apply to every guide

* Secrets (admin key, enrollment token, signing key, cosign key) are never typed on a command line, never committed and
  never pasted into a chat or an issue. The scripts read them from files, standard input or the environment.
* Plain HTTP between machines is for local development only and is labelled **INSECURE - DEV ONLY** wherever it appears.
* Writing these guides does not by itself make a deployment compliant with any framework; that needs an assessment.
