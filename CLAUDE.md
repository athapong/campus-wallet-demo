# Campus Wallet: agent instructions

`docs/brief.md` is the source of truth for scope, rules and the API contract. This is a sandbox with **simulated funds only**. Never connect it to real payment systems, real users or production data.

## Workflow

Use the `pstack-skill` skill for all engineering work in this repository. The overrides below take precedence over its playbook defaults.

1. **Design and refine before code.** Design every layer: data model, Go backend, React frontend, Docker Compose and CI. Then challenge the design and settle open product questions with the operator.
2. **Gate 1: stop after the plan.** Write the multi-phase plan, then stop and wait. Do not create Jira tickets or write application code until the operator says "go" in so many words.
3. **Tickets.** After "go", create one Jira Story per planned PR unit in project **CEA** on `athapong.atlassian.net`. This is the only Jira project you may touch. Never touch any other Jira project (including SCRUM) or Confluence, and never use destructive Jira operations.
4. **Parallel build in sub-sessions.** Use the Autopilot-stack playbook only. Never use Autopilot-full or Shipping. Each ticket's owner is a **separate Claude Code session** (a sub-session in its own worktree and branch), not a subagent inside this session, so the operator can watch and steer each one on its own.
   - Start every sub-session on the same model and effort as this session.
   - Brief each sub-session with its ticket key, its part of the plan, and these rules: follow CLAUDE.md, use the Feature playbook, write tests first, verify on the real app, open a draft PR, and never merge.
   - This session stays the coordinator. It tracks every sub-session, reviews each diff, runs an independent verification per PR, and babysits CI.
   - If this environment cannot start sessions, stop and tell the operator. Do not fall back to subagents silently.
5. **Pull requests.** Open every PR as a **draft**. This overrides the "never as a draft" default in the Opening a PR playbook.
6. **Gate 2: never merge.** A human approves and merges every PR. Deploys happen only through CI after a human merges. Never deploy from the agent.

## Hard limits

- Never force-push, and never push to `main`.
- Never run the worktree-cleanup or runtime-forensics playbooks on this machine.
- Never run `npm install` inside `.claude/skills/`.
- Local secrets live only in `.env.local`, which git ignores. Never create a `.env` file, never commit or force-add `.env.local`, and never print its values in output, logs or PR text. Add every new variable to `.env.example` with a placeholder value.
- Never weaken, skip or delete a test assertion to make a test pass. Report the exact command output, including failures.

## Engineering rules

- Money is integer satang end to end. No floating point for money anywhere.
- Keep business rules out of HTTP handlers and SQL adapters. All money movement (top-up, transfer, payment) goes through one core that owns the rules in the brief.
- Prove the four rules in the brief with automated tests that run against real PostgreSQL, not only mocks.
- Once the project has build, test and lint commands, list them in this file.
- `golangci-lint` v2 is installed on the demo machine. Run `golangci-lint run ./...` before opening a PR, and make CI run it too.

## CI and deploy

- Pull-request CI runs on GitHub-hosted runners (`runs-on: ubuntu-latest`). Never run a `pull_request` job on the self-hosted runner.
- Only the deploy job uses the self-hosted runner on the demo machine: `runs-on: [self-hosted, campus-wallet-demo]`, triggered by `push` to `main` (after a human merge) or `workflow_dispatch`.
- The deploy job takes its configuration from the runner host: it copies `$HOME/.config/campus-wallet-demo/.env.local` into the checkout. Never put secrets in workflow files or repository secrets.
- The deployed stack runs as Docker Compose project `campus-wallet-deploy` and owns host ports 8080 (API) and 3000 (web).
- Several sub-sessions run at once on the same machine. Give each worktree's local test stack its own Compose project name and its own host ports, so stacks never collide with each other or with the deployed stack.

## Commands

API (run in `api/`; Go tests start their own PostgreSQL through testcontainers, so Docker must be running):

- Format check: `gofmt -l .` (prints nothing when clean)
- Vet: `go vet ./...`
- Lint: `golangci-lint run ./...`
- Test: `go test -race ./...`
- Build: `go build ./...`

Web (run in `web/`):

- Install: `npm ci`
- Lint: `npm run lint`
- Typecheck: `npm run typecheck`
- Test: `npm test`
- Build: `npm run build`
- Dev server: `npm run dev` (proxies `/api` to `VITE_API_TARGET`, default `http://localhost:8080`)

Local stack (run from the repository root):

- `scripts/dev-stack.sh <slot> up|down|ps|logs` runs Compose project `cw-<slot>` with DB on `25400+slot`, API on `28000+slot` and web on `23000+slot`. Use the slot of your PR (slot N for PR PN). `down` also removes the slot's database volume.
- `API_URL=http://localhost:<28000+slot> WEB_URL=http://localhost:<23000+slot> scripts/smoke/00-health.sh` runs a smoke check against a slot. CI runs every `scripts/smoke/*.sh` against ports 8080 and 3000.
