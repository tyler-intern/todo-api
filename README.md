# todo-api

Go REST API for a local full-stack todo app. This service is the only layer that talks to PostgreSQL; the [todo-web](https://github.com/tyler-intern/todo-web) frontend calls it over HTTP.

**Default URL:** `http://localhost:3001`

## Prerequisites

- Go 1.21+
- PostgreSQL running locally (port `5432`)

## Setup

1. **Clone and enter the repo**

   ```bash
   git clone git@github.com:tyler-intern/todo-api.git
   cd todo-api
   ```

2. **Create a database** (example name `todo_dev`)

   ```bash
   createdb todo_dev
   ```

3. **Apply the schema**

   ```bash
   psql "$DATABASE_URL" -f schema.sql
   ```

   Use your real connection string, or set it in the next step first.

4. **Configure environment**

   ```bash
   cp .env.example .env
   ```

   Edit `.env`:

   | Variable | Example | Purpose |
   | -------- | ------- | ------- |
   | `PORT` | `3001` | HTTP listen port |
   | `DATABASE_URL` | `postgres://USER:PASSWORD@localhost:5432/todo_dev?sslmode=disable` | Postgres connection |

   Go does not load `.env` automatically. Before running:

   ```bash
   set -a && source .env && set +a
   ```

## Run

```bash
go run .
```

You should see: `API listening on http://localhost:3001`

**Smoke test:**

```bash
curl -s http://localhost:3001/health
# {"ok":true}
```

## API endpoints

| Action | Method | Path | Notes |
| ------ | ------ | ---- | ----- |
| Health | GET | `/health` | `{"ok":true}` |
| List | GET | `/todos` | JSON array, ordered by `hierarchy` |
| Create | POST | `/todos` | Body: `title` (required), optional `description`, `due_date` → `201` |
| Get one | GET | `/todos/:id` | Single todo |
| Update | PATCH | `/todos/:id` | Partial update; sets `updated_at` |
| Delete | DELETE | `/todos/:id` | `204 No Content` |
| Reorder | PUT | `/todos/reorder` | Body: `{"ids":["uuid",...]}` |

**Status codes:** `200`, `201`, `204`, `400`, `404`, `405`, `500`

### curl examples

```bash
curl -s http://localhost:3001/todos

curl -s -X POST http://localhost:3001/todos \
  -H "Content-Type: application/json" \
  -d '{"title":"Buy milk"}'

curl -s -X PATCH http://localhost:3001/todos/<id> \
  -H "Content-Type: application/json" \
  -d '{"completed":true}'
```

## Database schema

Table `todos`: `id` (UUID), `title`, `completed`, `hierarchy`, `created_at`, `updated_at`, `description`, `notes`, `due_date`.

Defined in [`schema.sql`](schema.sql).

## CORS

Allows `http://localhost:3000` so the Next.js dev app can `fetch()` this API from the browser.

## Related repo

- **[todo-web](https://github.com/tyler-intern/todo-web)** — Next.js UI (run on port `3000` while this API runs on `3001`)

## Project layout

```
todo-api/
├── main.go       # HTTP server, routes, handlers
├── schema.sql    # CREATE TABLE for todos
├── go.mod
├── .env.example
└── README.md
```
