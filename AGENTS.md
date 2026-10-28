# TrustWera — Agent Context

This file is the source of truth for continuing this project. Read it fully
before making changes. Update the milestone checkboxes when a step is done.

## Project

A trusted community services platform connecting local clients with skilled
and casual workers (electricians, plumbers, cleaners, gardeners, etc.) in
Kenya. Problem: word-of-mouth/WhatsApp/broker-based hiring is slow and
unverifiable. V1 solution: a simple, verified worker directory with search —
no in-app payments, chat, or bookings yet (those are V2+).

Full reasoning lives in `TrustWera.pdf` (design doc) if present in the repo —
this file is the condensed, current-state version of it.

## Architecture decisions (do not deviate without discussion)

- Layers: `handler → service → repository`, each behind an interface so the
  repository can be mocked in tests. No SQL in handlers, no HTTP concerns in
  the service layer.
- Routing: Go 1.22 stdlib `net/http.ServeMux` (method + path params, e.g.
  `mux.HandleFunc("GET /api/workers/{id}", ...)`). Deliberately NOT using
  chi/gin yet — introduce a router only when stdlib routing actually becomes
  painful (likely around auth middleware in M4), not before.
- Database: PostgreSQL via `pgx` (pgxpool), parameterized queries always,
  never string-concatenated SQL.
- Passwords: bcrypt (min cost 10–12), hashed at account-creation time even
  though login/auth isn't implemented until M4 — nothing to retrofit later.
- Frontend: vanilla HTML/CSS/JS, mobile-first, low-bandwidth. No framework.
- Migrations: plain forward-only `.sql` files in `db/migrations/`, run
  manually via `psql`/`docker exec` — no migration library yet.
- Deployment: Static frontend deploys to Vercel with clean URLs, security headers,
  and an `/api/*` proxy rewrite pointing to the externally-hosted Go backend. The Go
  server (`cmd/api`) requires persistent hosting with PostgreSQL (e.g. Render,
  Fly.io, Railway) and cannot run serverlessly on Vercel.

## Repo structure (current + planned)

```
trustwera-main/
├── index.html                    # landing page — DONE
├── assets/css/style.css
├── assets/js/script.js
├── cmd/api/main.go                # API & static server — wired with auth & workers
├── db/migrations/
│   ├── 0001_init_schema.sql       # DONE — users, worker_profiles, skills,
│   │                               worker_skills + skill seed data
│   ├── 0002_add_user_full_name.sql # DONE — add full_name to users table
│   └── 0003_accounts_and_kyc.sql  # DONE — years_experience, verified_at, kyc_verifications
├── docker-compose.yml              # DONE — local Postgres for dev
├── .env.example                    # DONE — DATABASE_URL, PORT, JWT_SECRET, ALLOWED_ORIGIN
├── internal/
│   ├── auth/                       # DONE — model, repo, service, handler, middleware
│   ├── db/db.go                    # DONE — pgx connection pool
│   └── worker/                     # DONE — model, repo, service, handler
├── workers/index.html              # Find Workers page
├── workers/profile.html            # Worker Profile page
└── become-a-worker/index.html      # Become a Worker page
```

## Milestone tracker

**M1 — Landing page: DONE.** Live at https://bwandere.github.io/trustwera/

**M2 — Backend setup + worker registration + search filters (DONE)**

- [x] `db/migrations/0001_init_schema.sql`
- [x] `docker-compose.yml` — local Postgres for dev
- [x] `.env.example` — `DATABASE_URL`, `PORT`
- [x] `internal/db/db.go` — pgx pool, `Connect()`/`Close()`
- [x] `internal/worker/model.go` — `WorkerProfile`, `Skill` structs
- [x] `internal/worker/repository.go` — interface + Postgres impl:
      `Create`, `GetByID`, `List(filters)`
- [x] `internal/worker/service.go` — validation/orchestration
- [x] `internal/worker/handler.go` — HTTP handlers
- [x] Wire into `cmd/api/main.go` (keep serving the static landing page too)
- [x] `GET /api/workers?trade=&location=&available=` — search & filtering
- [x] `POST /api/workers` — create profile (authenticated worker role required)
- [x] `GET /api/workers/{id}` — fetch one profile (phone hidden from signed-out requests)
- [x] `GET /healthz` — DB health check
- [x] Manually test all endpoints with `curl` before moving to M3

Deferred within/after M2: pagination, photo upload, edit/delete endpoints.

**M3 — Frontend: Find Workers + Become a Worker pages (IN PROGRESS)**
Build against the real M2/M4 endpoints via `fetch()` — no mock data.

**M4 — Auth: Backend Completed (Phase A)**
- [x] `db/migrations/0002_add_user_full_name.sql`
- [x] `internal/auth/model.go, repository.go, service.go, handler.go, middleware.go`
- [x] Password hashing with bcrypt (cost 12), HS256 JWT `tw_session` HttpOnly cookie
- [x] `POST /api/auth/register`, `POST /api/auth/login`, `POST /api/auth/logout`, `GET /api/auth/me`
- [x] Rate limiting (10 req/min), CORS handling, dummy bcrypt compare against timing attacks
- [ ] Frontend auth integration (Phase B)

**Postponed to V2+ (per design doc):** reviews/ratings, in-app messaging,
payments/escrow, booking calendar, notifications, multi-language support,
admin analytics dashboard, native mobile app.

## Conventions

- Commit style: small, scoped commits per sub-step — e.g.
  `feat(worker): add profile CRUD handlers`,
  `chore(db): add migration for worker_skills` — not one commit per milestone.
- Security: bcrypt password hashing, parameterized SQL only, validate/sanitize
  all inputs server-side, don't expose worker phone numbers to unauthenticated
  users, restrict file upload types/size for photos.
- `skills.name` values must exactly match the frontend's
  `<select id="service-needed">` option values (`electrician`, `plumber`,
  `carpenter`, `painter`, `mechanic`, `cleaner`, `gardener`, `security`) —
  no translation layer between frontend and DB.

## Instructions for the agent

- Work one unchecked step from the milestone tracker at a time, then stop for
  human review. Do not skip ahead or batch multiple unrelated steps together.
- Commit small, scoped commits locally using conventional commit style (e.g. feat(...), fix(...)), but NEVER run git push, never force anything, never rewrite history, and never change the remote.
- Before each commit, verify that .env, the server binary, .idea/ and .vscode/ are not staged, and run go vet ./... && go test ./... if Go code changed.
- After a step is completed and reviewed, update its checkbox above.
- If a design decision here seems wrong or outdated, flag it and ask rather
  than silently deviating.
