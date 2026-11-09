# P2P Network GPU — Frontend Architecture Guide

This document explains the frontend architecture in simple terms for developers who want to contribute to the web frontend.

## What Is the Frontend?

The frontend is a Next.js 16 React application that runs in the browser. It's the user-facing part of the P2P Network GPU — the website that regular people use to send prompts to AI models running on the network.

## Project Structure

```
P2P-AI-Web/TypeScript/src/
├── app/                 # Next.js App Router (pages and API routes)
│   ├── app/             # Authenticated pages (dashboard, chat, etc.)
│   │   ├── dashboard/   # Network overview
│   │   │   └── page.tsx # Dashboard page
│   │   ├── chat/        # Distributed inference chat
│   │   │   └── page.tsx # Chat page
│   │   ├── clusters/    # Cluster management (admin only)
│   │   │   └── page.tsx # Clusters page
│   │   ├── models/      # Model catalog
│   │   │   └── page.tsx # Models page
│   │   ├── peers/       # Peer management (admin only)
│   │   │   └── page.tsx # Peers page
│   │   │   └── page.tsx # Peers page
│   │   │   └── page.tsx
│   │   └── settings/    # User settings & API keys
│   │   │   └── page.tsx # Settings page
│   │   └── api/         # API routes (backend endpoints)
│   │       ├── chat/route.ts          # Distributed inference (SSE streaming)
│   │       ├── clusters/route.ts      # Cluster management
│   │       ├── models/route.ts        # Model catalog
│   │       ├── peers/route.ts         # Peer management
│   │       ├── settings/route.ts      # Gateway settings
│   │       ├── api-keys/route.ts      # API key management
│   │       ├── conversations/route.ts # Conversation management
│   │       ├── messages/route.ts      # Message management
│   │       ├── usage/route.ts         # Usage tracking
│   │       ├── rate-limit/route.ts    # Rate limiting
│   │       ├── projects/route.ts      # Project management
│   │       ├── supply/route.ts        # Supply compute (GPU/CPU)
│   │       ├── admin/route.ts         # Admin dashboard stats
│   │   │   └── auth/route.ts          # Authentication (login, register, logout)
│   │   └── layout.tsx   # Root layout with sidebar
│   ├── components/      # React components
│   │   ├── sidebar.tsx         # Navigation sidebar
│   │   ├── ui.tsx              # Base UI components (Badge, Button, Card, etc.)
│   │   ├── clusters-manager.tsx  # Cluster management UI
│   │   ├── peers-manager.tsx     # Peer management UI
│   │   ├── models-manager.tsx    # Model catalog UI
│   │   ├── chat-client.tsx       # Distributed inference chat UI
│   │   └── settings-manager.tsx  # User settings & API key UI
│   ├── lib/             # Business logic
│   │   ├── types.ts            # TypeScript type definitions
│   │   ├── scoring.ts          # Peer/model scoring & cluster placement
│   │   │   # Determines which peer should run which model
│   │   │   # Based on VRAM, CPU, latency, etc.
│   │   ├── network.ts          # Cluster placement & telemetry
│   │   │   # Manages peer capabilities and cluster assignment
│   │   ├── engine.ts           # Distributed inference pipeline
│   │   │   # validate → route → shard → dispatch → aggregate → compose
│   │   ├── inference.ts        # Ollama adapter
│   │   │   # Connects to local Ollama instance for real inference
│   │   ├── queries.ts          # Database queries
│   │   │   # Fetches data from PostgreSQL database
│   │   ├── auth.ts             # Authentication helpers
│   │   │   # Login, register, logout, session management
│   │   ├── bootstrap.ts        # Seed data loading from public CSVs
│   │   │   # Loads initial data (clusters, peers, models) from CSV files
│   │   └── utils.ts            # Shared utilities (clamp, newId, randInt, sleep)
│   └── db/                   # Database layer
│       ├── index.ts            # Database connection (Drizzle ORM + PostgreSQL)
│       └── schema.ts           # Database schema (tables, columns, relationships)
└── public/              # Static assets & seed data
    ├── clusters.csv            # Cluster definitions
    ├── gateway_config.csv      # Gateway configuration
    ├── peers.csv               # Peer definitions
    └── workload_jobs.csv       # Sample workload jobs
```

## Key Concepts

### 1. Pages vs. Components

- **Pages** (in `src/app/`): These are full pages that have their own URL. For example, `/chat` shows the chat interface.
- **Components** (in `src/components/`): These are reusable pieces of UI used inside pages. For example, `ChatClient` is used inside the chat page.

### 2. Server Components vs. Client Components

- **Server Components**: Run on the server, fetch data from the database, and send HTML to the browser. Used for pages that need to fetch data (like dashboard, clusters).
- **Client Components** (marked with `"use client"`): Run in the browser, can use React state and effects. Used for interactive components (like chat input, buttons).

### 3. API Routes

API routes are server-side endpoints that the frontend calls to get or send data. They're in `src/app/api/`.

Example flow:
1. User clicks "Send" in chat
2. `chat-client.tsx` sends POST request to `/api/chat`
3. Server processes the request (shards the prompt, sends to workers)
4. Server streams back tokens as SSE (Server-Sent Events)
5. Frontend displays tokens as they arrive

### 4. TypeScript Types

All types are defined in `src/lib/types.ts`. This ensures type safety across the frontend.

Key types:
- `PeerRow`: Represents a peer node in the network
- `ClusterRow`: Represents a cluster of peers
- `ModelRow`: Represents an AI model
- `MessageStats`: Statistics about an inference job
- `StreamEvent`: Events sent during streaming inference

### 5. The Inference Engine

The engine (`src/lib/engine.ts`) handles the distributed inference pipeline:

1. **validate**: Check if model exists and peers are available
2. **route**: Pick which clusters to use
3. **shard**: Split the prompt into pieces
4. **dispatch**: Send shards to peers
5. **aggregate**: Compress and combine results
6. **compose**: Generate final answer

---

## How to Contribute

1. **Read this document** to understand the architecture
2. **Read `docs/tutorials.md`** for step-by-step tutorials
3. **Pick a component** to work on (start with something small like fixing a typo or adding a feature to an existing component)
4. **Make your changes** and test them
5. **Submit a pull request**

### Good First Issues
- Add missing TypeScript types
- Improve error messages in the UI
- Add loading states to components
- Fix typos in documentation

### Good Second Issues
- Add new features to existing components
- Improve the chat UI (markdown rendering, code blocks, etc.)
- Add accessibility improvements
- Optimize performance

### Good Third Issues
- Implement new API routes
- Add new database tables
- Implement complex frontend features (file upload, drag-and-drop, etc.)

---

## Common Tasks

### Adding a New API Route

1. Create a new folder in `src/app/api/`
2. Create `route.ts` inside it
3. Export GET, POST, PUT, or DELETE functions
4. Import `db` from `@/db` to access the database
5. Return `NextResponse.json()` with the result

### Adding a New Page

1. Create a new folder in `src/app/app/`
2. Create `page.tsx` inside it
3. Export a default React component
4. Add the page to the sidebar in `src/components/sidebar.tsx`

### Adding a New Component

1. Create a new file in `src/components/`
2. Export a React component
3. Import and use it in a page

---

## Security Notes

- Never hard-code credentials or API keys
- All API routes should validate input
- User authentication is required for most endpoints
- Admin actions require admin role
- Never log secrets or PII
