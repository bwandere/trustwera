# trustwera
A community platform connecting trusted local workers with households and small businesses. Built with Go, HTML, CSS, and JavaScript.

This is **not** a freelancing marketplace like Fiverr or Upwork. It's
deliberately scoped to one problem: helping a local community find and trust
each other for everyday work.
 
## Current Milestone: Backend API & Frontend Workers Directory

The landing page and Find Workers directory are built, featuring live search filters, active filter chips, and responsive pagination. The Go backend API (`/api/workers`) with PostgreSQL support is implemented. Placeholder pages are in place for worker profiles and upcoming auth/registration flows.

## Deploying the Frontend to Vercel

The static frontend is configured for deployment to Vercel:
- **Static Deployment**: Vercel serves `frontend/` via `outputDirectory` (no build step, framework preset "Other").
- **Configuration (`vercel.json`)**: Configured with `cleanUrls: true`, asset caching, and security headers (`X-Content-Type-Options`, `Referrer-Policy`, `X-Frame-Options`).
- **API Proxying**: `/api/*` is proxied to the external Go API via `vercel.json`. Frontend uses relative API paths (`API_BASE: ""`) to stay same-origin.
- **Backend Hosting Requirement**: The Go backend (`backend/cmd/api`) requires a persistent runtime with PostgreSQL (e.g., Render, Fly.io, or Railway) and cannot run serverlessly on Vercel.
 
## Project Structure

```
trustwera/
├── frontend/                 # Static frontend (served by Go, deployable to Vercel)
│   ├── index.html
│   ├── 404.html
│   ├── assets/
│   ├── workers/ about/ account/ become-a-worker/ home/ login/ register/
│   └── ...
├── backend/                  # Go API and server
│   ├── cmd/api/main.go       # Serves frontend + API
│   ├── internal/
│   ├── db/migrations/
│   ├── go.mod
│   └── go.sum
├── docker-compose.yml        # Local Postgres
├── vercel.json               # Vercel static config (outputDirectory=frontend)
└── README.md
```

The frontend is deliberately decoupled from the Go backend: `index.html` and
`assets/` can be opened directly in a browser with no server at all. The Go
server in `cmd/api/` just serves those same files over HTTP — nothing more,
for now.
 
## API Endpoints

### Auth
- `POST /api/auth/register` — Register a new `client` or `worker` account. Returns safe user and sets `tw_session` HttpOnly cookie.
- `POST /api/auth/login` — Authenticate with email and password. Returns safe user and sets `tw_session` HttpOnly cookie.
- `POST /api/auth/logout` — Clears the session cookie.
- `GET /api/auth/me` — Returns the currently authenticated user or `401 Unauthorized`.

### Workers
- `GET /api/workers?trade=&location=&available=` — List worker profiles matching optional filters. Worker phone numbers are stripped if requested by a signed-out visitor.
- `POST /api/workers` — Create a worker profile. Requires an authenticated user with role `worker`.
- `GET /api/workers/{id}` — Retrieve a single worker profile. Contact numbers are hidden unless signed in.

### System
- `GET /healthz` — Service and database health check (`200 OK` or `503 Service Unavailable`).

## Database Migrations

Apply migrations in order:

### 1. Using Docker (`docker exec`)
```bash
docker exec -i trustwera_db psql -U postgres -d trustwera < backend/db/migrations/0001_init_schema.sql
docker exec -i trustwera_db psql -U postgres -d trustwera < backend/db/migrations/0002_add_user_full_name.sql
```

### 2. Using plain `psql`
```bash
psql "$DATABASE_URL" -f backend/db/migrations/0001_init_schema.sql
psql "$DATABASE_URL" -f backend/db/migrations/0002_add_user_full_name.sql
```

## Running It

### Prerequisites
- Go 1.25+
- PostgreSQL (or local Docker container via `docker compose up -d`)
- `.env` configured with `DATABASE_URL` and `JWT_SECRET` (at least 32 characters)

```bash
go run ./backend/cmd/api
```
 
Then visit `http://localhost:8082` (or your configured `PORT`).
 
Default is `8082`; override with `PORT`:

```bash
PORT=3000 go run ./backend/cmd/api
```
 
## Tech Stack
 
- **Frontend**: plain HTML5, CSS3, vanilla JavaScript — no frameworks, no
  build step, by design (this milestone is also about being comfortable
  without tooling doing the work).
- **Backend**: Go, standard library only for now (`net/http`). A routing
  library, PostgreSQL, and authentication are planned for later milestones,
  not this one.
## Roadmap
 
Landing page → worker registration/profiles → search & filtering →
authentication → service requests → (later) reviews, messaging, and
scheduling. See the project design doc for the full milestone breakdown.