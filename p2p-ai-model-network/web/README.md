# P2P Network GPU — Web Frontend

The web frontend provides a Next.js 16 React application for managing the P2P Network GPU distributed inference network.

## Project Structure

```
web/
├── src/
│   ├── app/                    # Next.js App Router pages
│   │   ├── layout.tsx          # Root layout
│   │   ├── page.tsx            # Redirect to /dashboard
│   │   ├── app/                # Authenticated app routes
│   │   │   ├── layout.tsx      # App layout with sidebar
│   │   │   ├── dashboard/      # Network overview dashboard
│   │   │   │   └── page.tsx    # Dashboard page
│   │   │   ├── chat/           # Distributed inference chat
│   │   │   │   └── page.tsx    # Chat page
│   │   │   ├── clusters/       # Cluster management (admin)
│   │   │   │   └── page.tsx    # Clusters page
│   │   │   ├── models/         # Model catalog management
│   │   │   │   └── page.tsx    # Models page
│   │   │   ├── peers/          # Peer node management (admin)
│   │   │   │   └── page.tsx    # Peers page
│   │   │   ├── settings/       # User settings & API keys
│   │   │   │   └── page.tsx    # Settings page
│   │   │   └── api/            # API routes
│   │   │       ├── chat/route.ts           # SSE streaming inference
│   │   │       ├── clusters/route.ts      # Cluster CRUD
│   │   │       ├── models/route.ts        # Model CRUD
│   │   │       ├── peers/route.ts         # Peer CRUD
│   │   │       ├── settings/route.ts      # Gateway settings
│   │   │       ├── api-keys/route.ts      # API key management
│   │   │       ├── conversations/route.ts # conversation CRUD
│   │   │       ├── messages/route.ts      # message CRUD
│   │   │       ├── usage/route.ts         # usage tracking & limit checking
│   │   │       ├── rate-limit/route.ts    # rate limit checking & recording
│   │   │       ├── projects/route.ts      # project CRUD & membership
│   │   │       ├── supply/route.ts        # supply compute (GPU/CPU contribution)
│   │   │       ├── admin/route.ts         # admin dashboard stats & user management
│   │   │       └── auth/route.ts          # authentication (login, register, logout)
│   │   ├── components/         # React components
│   │   │   ├── sidebar.tsx         # navigation sidebar
│   │   │   ├── ui.tsx              # base UI components
│   │   │   ├── clusters-manager.tsx
│   │   │   ├── peers-manager.tsx
│   │   │   ├── models-manager.tsx
│   │   │   ├── chat-client.tsx     # distributed inference chat with project selection & usage display
│   │   │   └── settings-manager.tsx # user settings & API key management
│   │   ├── lib/                # business logic
│   │   │   ├── types.ts            # TypeScript type definitions
│   │   │   ├── scoring.ts          # peer/model scoring & cluster placement
│   │   │   ├── network.ts          # cluster placement & telemetry
│   │   │   ├── engine.ts           # distributed inference pipeline
│   │   │   ├── inference.ts        # Ollama adapter
│   │   │   ├── queries.ts          # database queries
│   │   │   ├── auth.ts             # authentication helpers
│   │   │   ├── bootstrap.ts        # seed data loading
│   │   │   └── utils.ts            # shared utilities
│   │   └── db/                   # database layer
│   │       ├── index.ts            # connection & drizzle instance
│   │       └── schema.ts           # database schema
│   └── public/                 # static assets & seed data
│       ├── clusters.csv            # cluster definitions (4-way tier design)
│       ├── gateway_config.csv      # gateway configuration (zstd compression, apex ≥64GB)
│       ├── peers.csv               # peer definitions (8 peers across 4 tiers)
│       └── workload_jobs.csv       # sample workload jobs with compression stats
├── package.json
├── next.config.ts
├── tsconfig.json
├── tailwind.config.ts
├── postcss.config.mjs
├── .env.example            # environment variable template
├── .gitignore              # git ignore rules
└── README.md               # this file
```

## Features

### For End Users

- **Chat Interface**: Send prompts to AI models running on the P2P network
- **File Attachments**: Attach text files (txt, md, json, csv, etc.) for context
- **Model Selection**: Choose from available models running on peers
- **Conversations**: Save and resume conversations
- **Project Management**: Create and join projects with usage limits
- **Progress Tracking**: Real-time progress, ETA, and stage information during inference

### For Administrators

- **Dashboard**: Network overview with peer health, cluster capacity, and recent jobs
- **Cluster Management**: Create, edit, and delete clusters; rebalance peers
- **Peer Management**: Enroll peers, assign models, monitor health
- **Model Catalog**: Add, edit, and remove models from the catalog
- **API Key Management**: Create and revoke API keys for programmatic access
- **Admin Dashboard**: View system-wide statistics and usage metrics

### Architecture

The frontend uses Next.js 16 with the App Router and communicates with the gateway API via REST and SSE (Server-Sent Events) for streaming inference responses.

### Database

The frontend uses PostgreSQL with Drizzle ORM for data persistence. The schema includes:
- Users and authentication
- API keys
- Peers (GPU/CPU workers)
- Clusters (worker groups)
- Models (AI models available in the network)
- Conversations and messages
- Inference jobs
- Usage statistics
- Rate limits
- Projects and project membership

### Getting Started

```bash
cd web

# Install dependencies
npm install

# Copy environment variables
cp .env.example .env

# Configure DATABASE_URL and OLLAMA_URL in .env

# Set up the database (run the SQL schema in p2p-ai-model-network/database/schema.sql)

# Start the development server
npm run dev

# Open http://localhost:3000
```

### Accounts

There are no default credentials. Registration is closed unless `ALLOW_REGISTRATION=true`. The first admin is created
once at startup from `ADMIN_EMAIL`/`ADMIN_PASSWORD` (12+ characters) only if no admin exists; remove them afterwards.
See [docs/SECURITY.md](docs/SECURITY.md).

### API Endpoints

| Endpoint | Method | Description |
|----------|--------|-------------|
| `/api/chat` | POST | Distributed inference with SSE streaming |
| `/api/clusters` | GET/POST | List or create clusters |
| `/api/models` | GET/POST | List or create models |
| `/api/peers` | GET/POST | List or create peers |
| `/api/settings` | GET/PATCH | Gateway configuration |
| `/api/api-keys` | POST/DELETE | API key management |
| `/api/conversations` | GET/POST | Conversation CRUD |
| `/api/messages` | GET/POST | Message CRUD |
| `/api/usage` | GET/POST | Usage tracking & limit checking |
| `/api/rate-limit` | POST | Rate limit checking & recording |
| `/api/projects` | GET/POST/PATCH/DELETE | Project CRUD & membership |
| `/api/supply` | GET/POST | Supply compute (GPU/CPU contribution) |
| `/api/admin` | GET/POST | Admin dashboard stats & user management |
| `/api/auth` | POST/DELETE | Authentication (login, register, logout) |

### Environment Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `DATABASE_URL` | `postgres://p2p:p2p_password@localhost:5432/p2p_network_gpu` | PostgreSQL connection string |
| `OLLAMA_URL` | `http://localhost:11434` | Ollama backend URL |
| `GATEWAY_URL` | `http://localhost:8080` | Gateway URL for inference |
| `NEXT_PUBLIC_APP_URL` | `http://localhost:3000` | Frontend URL |

### License

Open source. See individual project files for license information.
