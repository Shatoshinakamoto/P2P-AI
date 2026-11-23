# `git_commit`: save an agent's work as a checkpoint, a patch or a commit on your computer (design)

Status: **design, 2026-11-23** (ADR-019 T4, roadmap rank 5). Pheonix chose to support all three ways (2026-11-23).
Build order: checkpoint first, then patch, then the commit on the person's computer. Related:
[sandbox-workspace-tools.md](sandbox-workspace-tools.md), [node-workspace-sync.md](node-workspace-sync.md),
[projects-and-workspaces.md](projects-and-workspaces.md).

## 1. Overview

An agent works on a copy of the project on a node. Sandbox jobs run on a snapshot of that copy that is thrown away,
so `git commit` inside the sandbox never reaches anything. What a person wants from "commit" is that the agent's
work is saved under a message, can be looked at and undone, and can end up in their own git repository. `git_commit`
gives that in three ways, picked by `mode`:

| `mode` | What happens | Who needs what |
|---|---|---|
| `checkpoint` (default) | The copy's changes come back into the project as a new version (the existing delta collection), and that version is kept as a **named checkpoint** with the message | Nothing extra: works for every client and model |
| `patch` | A checkpoint, plus a `git format-patch` style patch (message and unified diff) of what changed since the previous checkpoint, to download | The person applies it with `git am` |
| `local` | A checkpoint and its patch, plus a **request** to the person's IDE or desktop app, which shows the message and diff and, once the person approves, applies it in their own repository and commits it there | The IDE or desktop app open and signed in |

## 2. How it works

```mermaid
sequenceDiagram
  participant M as Model (agent run or MCP exec session)
  participant G as Gateway
  participant N as Node (project copy)
  participant A as IDE or desktop app
  M->>G: git_commit {message, mode}
  Note over G: write class: editor role + per-call approval
  G->>N: workspace_delta (existing, signed)
  N-->>G: changed files (uploaded, scanned)
  G->>G: commit as version V, checkpoint C {message, V, previous checkpoint}
  opt mode patch or local
    G->>G: build the patch (previous checkpoint -> V), kept with C
  end
  G-->>M: {checkpoint_id, version, added, modified, deleted, patch?}
  opt mode local
    A->>G: GET /v1/projects/{id}/checkpoints?local=pending
    A->>A: show message and diff, the person approves
    A->>A: git apply --index, git commit -m (own repo, own identity)
    A->>G: POST .../checkpoints/{cid}/local {state: committed, commit: <sha>}
  end
```

- **Checkpoint:** a project snapshot (`SnapshotMeta`) with a `message` (up to 4,000 bytes; its first line, up to 200
  bytes, is the label) and the id of the previous checkpoint. Counts toward the 50 snapshots of a project.
- **Patch:** built in the gateway from the two versions' files (text files up to 1 MiB, line diff with a bound on
  work; other files are listed as binary changes), in `git format-patch` form with `From`, `Subject` and the diff,
  so `git am` and `git apply` take it.
- **Local commit:** the app never runs a command the gateway sends: it runs its own fixed `git apply --index` and
  `git commit -F -` with the message on standard input, in the folder the person opened, after the person said yes.

## 3. How it is secure

| Threat | Control | Reference |
|---|---|---|
| A model saves or publishes changes nobody looked at | Write class: editor role and a per-call approval in runs and MCP sessions; `local` adds the person's own yes in the app | NIST AC-3, OWASP LLM06 |
| A message that injects into a command or a header | The message is data: stored as text, put in the patch's `Subject` and body with line breaks normalised, given to `git commit -F -` on standard input, never on a command line | CWE-77, CWE-88, CWE-93 |
| A patch that writes outside the repository | Paths come from the project manifest (already validated: relative, no `..`); the app also runs `git apply --index` which refuses paths outside the work tree, and checks the paths itself | CWE-22 |
| Changes the node made up | The existing delta checks (hashes, scan, conflicts) decide what becomes the version | NIST SI-7, CWE-345 |
| The app committing somewhere unexpected | Only in the folder the person opened, only after the person saw the diff, with the person's own git identity | NIST AC-3 |
| Huge patches | Size caps on files, lines and the patch; beyond them the patch lists the file as changed without a diff | CWE-400, CWE-770 |

## 4. Status of each part

| Part | Status |
|---|---|
| Checkpoint | to build first |
| Patch | after the checkpoint |
| Local commit (IDE, desktop app) | after the patch; IDE and desktop changes |

This page becomes the feature page when the first part is built.
