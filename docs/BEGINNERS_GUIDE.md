# P2P Network GPU — Beginner's Guide

Welcome to the P2P Network GPU project! This guide explains everything in simple terms so anyone can understand and contribute, even if you're new to distributed systems or GPU computing.

## What Is This Project?

Imagine you have a powerful gaming computer with a great graphics card (GPU), but you only use it for gaming a few hours a day. The rest of the time, that GPU power sits idle. Meanwhile, someone else might need GPU power to run an AI model but doesn't have a powerful computer.

This project lets people share their unused GPU and CPU power with others, creating a "P2P" (peer-to-peer) network — like a carpool for computer power. Instead of every person buying their own expensive GPU, everyone shares what they have.

## The Three Parts of the Network

Think of this like a delivery company:

| Part | What It Does | Analogy |
|------|-------------|---------|
| **Worker Peers** | People who offer their GPU/CPU power | Delivery drivers with cars |
| **Gateway Peer** | Coordinates everything, decides who does what | Dispatch center that assigns deliveries |
| **Web Frontend** | Website where users send requests and see results | Customer website where you place orders |

## The Four Main Parts You Can Work On

### Project A: P2P-AI-Nodes (The Workers)
This is the software that runs on people's computers to offer their GPU or CPU power to the network. Think of it as the "driver app" that delivery drivers install.

**Languages:** C++, Go, Rust

### Project B: P2P-AI-Gateways (The Gateway)
This is the central coordinator. It decides which worker should handle which request, keeps track of who's online, and makes sure everything runs smoothly. Think of it as the "dispatch system."

**Languages:** Go, Rust, TypeScript

### Web Frontend (The Website)
This is the website that regular people use. They can:
- Send prompts to AI models running on the network
- See which peers are online
- Track their usage
- Create projects and share them with others

**Language:** TypeScript (React)

### Protocol (The Rules)
This is the "language" that all parts use to talk to each other. It's like a shared language that ensures everyone understands each other.

---

## How a Request Flows Through the Network

Here's what happens when someone sends a prompt:

1. **User sends a prompt** → "Explain quantum computing" → sent to the Gateway
2. **Gateway receives it** → Checks which peers are online and have the right model
3. **Gateway splits the work** → Splits the prompt into smaller pieces (shards)
4. **Gateway sends shards to workers** → Each worker gets a piece to process
5. **Workers process their shards** → Each worker runs their part on their GPU
6. **Workers send results back** → Compressed results go back through the Gateway
7. **Gateway combines everything** → Creates one final answer
8. **User gets the answer** → The final response appears in the chat

## The 4-Way Cluster System

Workers are grouped into "clusters" based on their hardware power:

| Cluster | What It Is | VRAM Needed | What It Does |
|---------|-----------|-------------|--------------|
| Tier 1 | Standard GPU Workers | 8-32 GB | Process input shards (first step) |
| Tier 2 | Aggregator Clusters | 32-64 GB | Combine results from tier 1 |
| Tier 3 | Apex Prep Clusters | 64-96 GB | Prepare for final synthesis |
| Tier 4 | Apex Cluster | 64-96 GB+ | Final answer synthesis (highest quality) |

Think of it like a restaurant:
- Tier 1 (Line cooks): Prepare ingredients
- Tier 2 (Sous chefs): Combine ingredients
- Tier 3 (Executive sous chef): Final preparation
- Tier 4 (Head chef): Final plating and quality check

## Compression (Saving Bandwidth)

When data moves between clusters, it gets compressed to save internet bandwidth. Think of it like zipping a file before emailing it — the recipient unzips it when they receive it.

- **zstd-json-binary**: Best compression (3.89x smaller), good speed
- **lz4-msgpack**: Fastest compression (2.95x), lower latency
- **toon-compact**: Token-oriented (3.45x), good for text

## User Roles

| Role | What They Can Do |
|------|-----------------|
| **Regular User** | Send prompts, see available models, join projects, contribute GPU/CPU power |
| **Admin User** | Everything regular users can do, plus manage clusters, peers, and system settings |

## Next Steps

- [ ] **Read the Architecture Overview** (`docs/architecture.md`) — Understand how everything fits together
- [ ] **Read the Build Instructions** (`BUILD.md`) — Learn how to compile and run the code
- [ ] **Read the Tutorials** (`docs/tutorials.md`) — Step-by-step guides for common tasks
- [ ] **Pick a Project to Contribute To** — Choose C++, Go, TypeScript, or Rust based on your skills
- [ ] **Read the Security Standards** (`CLAUDE.md`) — Learn security best practices before contributing

---

## Frequently Asked Questions

**Q: Do I need a GPU to use this?**
A: No! You can use the network as a regular user without owning a GPU. You only need a GPU if you want to supply power to the network.

**Q: Do I need to know C++ to contribute?**
A: No! You can contribute in Go, TypeScript, Rust, or even just documentation and testing.

**Q: Is my data safe?**
A:** Data is encrypted in transit (mTLS), but workers can see the data they process. For sensitive data, use the "private" trust profile.

**Q: How do I earn by supplying GPU power?**
A: This is planned for future versions (public network with economics/resource accounting).
