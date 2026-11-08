# Contributor Terms (template)

Version: 2026-11-08 (draft). Template, not legal advice; see [README.md](README.md).

These terms are for people who run a P2P-AI node that serves a gateway run by `<operator name>`. They explain what the
node does on your machine and what you agree to. Read them before you enroll a node.

## 1. What the node does on your computer

- It runs language models through your local Ollama and answers requests the gateway sends.
- It only accepts a fixed set of typed operations. The gateway cannot make it run programs, open files or reach other
  machines (ADR-004, [../DECISIONS.md](../DECISIONS.md)).
- It uses your processor, graphics card, memory, disk space, network and electricity while it works. You can set limits
  in the node's settings, and you pay for your own electricity and connection.
- It talks only to the gateway address you configure, over TLS when the gateway has a certificate.

## 2. What you will see, and what you must do with it

- **You will see prompts, files and answers in plain text** while your node processes them. You agree not to store,
  read, copy or share them beyond what the node needs, and not to change answers.
- You agree to keep your node's identity key and node token secret, and to tell `<operator contact>` at once if you
  think they have leaked.
- You agree to follow the [acceptable use policy](acceptable-use.md).

## 3. Trust level of your node

Your node starts at the level the operator chose for new nodes, usually `public` on an open network. At `public` it only
gets requests whose senders agreed that unknown operators may see them. The operator may raise your node to `trusted`
after checking who you are. You cannot set the level yourself. See [../public-network.md](../public-network.md).

## 4. What the gateway records about you and your node

- Your node's name, identity key, the hardware it reports, the models it reports, its IP address, when it was online,
  how many requests it served and how many failed.
- Checks of its answers (known-answer prompts and duplicate checks) and the resulting score.
- If you have a contributor account: your account name and email.

Admins can see this. Other users cannot. How long it is kept: `<retention period>`.

## 5. How your agreement is recorded

When an admin approves your node, the approval records the version of these terms you accepted and the date. If the
terms change, you will be asked to accept the new version before your node is approved again.

## 6. How to stop

Stop the node at any time. To leave for good, also ask `<operator contact>` to remove your node and approval. The
gateway then stops sending you requests at once. Records about past work are kept for `<retention period>` and then
deleted.

## 7. No payment, no guarantee

Unless the operator says otherwise in writing, contributing is voluntary and unpaid. The node software is provided under
the Apache License 2.0, "as is", without warranty (see the repository's `LICENSE`).
