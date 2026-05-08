# Jira-like Backend MVP

Minimal backend in Go using:
- Clean architecture style (`controller -> service -> repository`)
- PostgreSQL (Supabase-compatible)
- REST APIs
- WebSocket broadcast for realtime board updates

## Run locally

### Option 1: Docker Compose
```bash
docker compose up --build
```

API runs on `http://localhost:8080`.

### Option 1B: Docker with Supabase DB
1. Copy `.env.supabase.example` to `.env.supabase`.
2. Put your real Supabase Postgres URL in `SUPABASE_DATABASE_URL`.
3. Run:
```bash
docker compose --env-file .env.supabase -f docker-compose.supabase.yml up --build
```

This runs only the API container and connects to Supabase PostgreSQL.

Default DB URL if not set:
`postgres://postgres:postgres@localhost:5432/jira_mvp?sslmode=disable`

## Auth model
- JWT-based auth is enabled.
- Public endpoints:
  - `POST /api/auth/register`
  - `POST /api/auth/login`
- All other `/api/*` endpoints require:
  - `Authorization: Bearer <token>`
- `GET /ws?project_id=:id` is also protected with Bearer auth.

## Endpoints

- `GET /health`
- `GET /ws?project_id=:id`

### Project
- `POST /api/projects`
- `GET /api/projects/:id/board`

### Issue
- `POST /api/projects/:id/issues`
- `GET /api/projects/:id/issues`
- `PATCH /api/issues/:id`
- `POST /api/issues/:id/transitions`
- `POST /api/issues/:id/watch`
- `DELETE /api/issues/:id/watch`

### Sprint
- `POST /api/projects/:id/sprints`
- `GET /api/projects/:id/sprints`
- `POST /api/sprints/:id/start`
- `POST /api/sprints/:id/complete`
- `PATCH /api/sprints/:id`
- `DELETE /api/sprints/:id`

### Comments
- `POST /api/issues/:id/comments`
- `GET /api/issues/:id/comments`

### Notifications
- `GET /api/notifications`
- `POST /api/notifications/:id/read`
  - Cursor pagination supported with `?limit=&cursor=...`

### Activity
- `GET /api/projects/:id/activity`
  - Cursor pagination supported with `?limit=&cursor=...`

### Search
- `GET /api/search?project_id=:id&q=term&status=...&assignee_id=...&type=...`
  - Searches issue `title`, `description`, and related `comments.body`.
  - Cursor pagination supported with `?limit=&cursor=...`

## Workflow rules
Hardcoded transitions:
- `todo -> in_progress`
- `in_progress -> in_review`
- `in_review -> done`

Invalid transitions return `422`.

## Issue & comment payload support
- Issue creation supports:
  - `type`: `epic|story|task|bug|subtask` (default `task`)
  - `parent_id`: optional (required for `subtask`, forbidden for `epic`)
- Comment creation supports:
  - `parent_id`: optional (threaded replies)
- Mentions in comments create notifications. Supported mention formats:
  - `@<user-id>`
  - `@<email>`
  - `@<display_name_with_underscores>`

## Notes / trade-offs
- No Redis, no queues, no event replay.
- WebSocket is broadcast-only (in-memory hub).
- Search uses SQL `ILIKE`, not full-text parser.
- Migrations run at app startup (`001` to `005`).

## Assignment coverage snapshot
Implemented in this submission:
- Core relational model for projects, issues, sprints, users, comments, activity logs
- Issue hierarchy (`type`, `parent_id`) and threaded comments (`parent_id`)
- Project/issue/sprint/comment/activity/search APIs
- Sprint lifecycle + CRUD (`create`, `list`, `update`, `delete`, `start`, `complete`)
- Workflow transition validation with `422` response on invalid moves
- Concurrency conflict handling on issue update via `version`
- Realtime websocket board events
- JWT Bearer auth for business APIs and `/ws`
- Watchers, mentions, notifications, and cursor pagination for activity/notifications/search

Not implemented yet (explicit trade-offs):
- Project-configurable workflow definitions (current transitions are hardcoded)
- Custom fields system per project (text/number/dropdown/date)
- WebSocket presence/replay/reconnect semantics
- Structured query parser (`priority >= ...` style DSL)
- Full-text indexing engine (currently SQL `ILIKE`)
