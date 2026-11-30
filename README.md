# Campus Wallet (demo sandbox)

Starter repository for the CMU Roadshow live demo. **Simulated funds only**: no real money and no real users.

The product brief is in [docs/brief.md](docs/brief.md). The design every PR builds against is in [docs/design.md](docs/design.md), and the build plan is in [docs/plan.md](docs/plan.md).

## Layout

- `api/` is the Go API (its own Go module, `campuswallet/api`).
- `web/` is the React web app (Vite, TypeScript). In the container, nginx serves it and proxies `/api/` to the API.
- `docker-compose.yml` runs the database, API and web app.
- `scripts/dev-stack.sh` runs a separate stack per worktree; `scripts/smoke/` holds live checks.

## Local configuration

Local settings and passwords live in `.env.local`, which git ignores. `.env.example` lists every variable with a placeholder. Create your copy once and set your own values:

```bash
cp .env.example .env.local
```

Do not use a `.env` file and never commit `.env.local`.

## Run the whole stack

```bash
docker compose up -d --build --wait
```

The API answers on <http://localhost:8080/healthz> and the web app on <http://localhost:3000>. The host ports come from `DB_HOST_PORT`, `API_HOST_PORT` and `WEB_HOST_PORT` (defaults 5432, 8080 and 3000). Stop it with `docker compose down`.

Check it is healthy:

```bash
scripts/smoke/00-health.sh
```

## Run a stack per worktree

Several worktrees can run at once without sharing ports. Slot N runs Compose project `cw-N` with the database on port `25400+N`, the API on `28000+N` and the web app on `23000+N`:

```bash
scripts/dev-stack.sh 1 up
API_URL=http://localhost:28001 WEB_URL=http://localhost:23001 scripts/smoke/00-health.sh
scripts/dev-stack.sh 1 down
```

If the worktree has no `.env.local`, the script copies the main checkout's file.

## Develop without Docker

API, in `api/` (needs PostgreSQL reachable at `DB_HOST`:`DB_PORT` and the `POSTGRES_*` variables in the environment):

```bash
go run ./cmd/api
```

Web, in `web/` (proxies `/api` to `VITE_API_TARGET`, default `http://localhost:8080`):

```bash
npm ci
npm run dev
```

The build, test and lint commands are listed in [CLAUDE.md](CLAUDE.md#commands).
