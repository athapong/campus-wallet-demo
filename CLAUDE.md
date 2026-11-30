# Campus Wallet: agent instructions

`docs/brief.md` is the source of truth for scope, rules and the API contract. This is a sandbox with **simulated funds only**. Never connect it to real payment systems, real users or production data.

## Workflow

Use the `pstack-skill` skill for all engineering work in this repository. The overrides below take precedence over its playbook defaults.

1. **Design and refine before code.** Design every layer: data model, Go backend, React frontend, Docker Compose and CI. Then challenge the design and settle open product questions with the operator.
2. **Gate 1: stop after the plan.** Write the multi-phase plan, then stop and wait. Do not create Jira tickets or write application code until the operator says "go" in so many words.
3. **Tickets.** After "go", create one Jira Story per planned PR unit in project **CEA** on `athapong.atlassian.net`. This is the only Jira project you may touch. Never touch any other Jira project (including SCRUM) or Confluence, and never use destructive Jira operations.
4. **Parallel build in sub-sessions.** Use the Autopilot-stack playbook only. Never use Autopilot-full or Shipping. Each ticket's owner is a **separate Claude Code session** (a sub-session in its own worktree and branch), not a subagent inside this session, so the operator can watch and steer each one on its own.
   - Start every sub-session on the same model and effort as this session.
   - Brief each sub-session with its ticket key, its part of the plan, and these rules: follow CLAUDE.md, use the Feature playbook, write tests first, verify on the real app, capture evidence and attach it to the Jira ticket (see "Evidence and Jira"), open a draft PR, and never merge.
   - This session stays the coordinator. It tracks every sub-session, reviews each diff, runs an independent verification per PR, and babysits CI.
   - If this environment cannot start sessions, stop and tell the operator. Do not fall back to subagents silently.
5. **Pull requests.** Open every PR as a **draft**. This overrides the "never as a draft" default in the Opening a PR playbook.
6. **Gate 2: never merge.** A human approves and merges every PR. Deploys happen only through CI after a human merges. Never deploy from the agent.
   - Merge protocol, learned in rehearsal R1: the operator merges **one PR at a time** and never with `--delete-branch`.
   - Before each merge, the coordinator retargets the PRs stacked on the last merged PR to `main`, closes and reopens each one to get fresh CI against `main`, and confirms that the next PR's base is `main` and its CI is green.
   - The coordinator deletes feature branches only after the last merge.
   - The deploy PR merges **last**, so the first deploy ships the whole app.
7. **Stage stop point.** When the operator asks for a stage checkpoint, stop when every PR except the deploy PR is merged. Then write a handoff note to `$EVIDENCE_DIR/stage-handoff.md` (see "Evidence and Jira") covering the PR left to merge, its diff summary, the evidence links, and the exact commands for the live part. Do not merge it.
8. **Checkpoints.** Tag the commit on `main` at each milestone with a lightweight local tag `<round>/cp-<step>` (for example `r2/cp-gate1`, `r2/cp-p3-merged`), and record each tag in the timeline. Push tags only when the operator asks.

## Evidence and Jira

Every step leaves evidence that a person can check later, and every ticket shows that each acceptance criterion is covered.

**Where evidence lives.** Write evidence outside the repository, under `$EVIDENCE_DIR`. The default is `~/cmu-roadshow-evidence/<round>/`, and the operator names the round (for example `r2`). Never commit evidence to the repository.
- `<ticket>/commands.log`: every build, test, lint, smoke and CI command with its real output, appended with `tee`. Strip nothing except secrets.
- `<ticket>/ui/`: screenshots named `<nn>-<screen>-<state>.png` and a `walk.md`.
- `timeline.tsv` (the coordinator only): one row per event with columns `time	round	ticket	event	detail`. Events include gate reached or approved, sub-session started, PR opened, CI result, merge, deploy and checkpoint tag.
- The pstack decision trail (`show-me-your-work`) goes in `<ticket>/decisions.tsv`.

**UI walk at every UI step.** After verifying any PR that changes the web app, and again after every deploy:
- Drive the real app in a browser at 375×812.
- Visit every screen the PR touches. Screenshot each state you exercised: normal, success, error (for example insufficient funds), and empty.
- `walk.md` lists each step, the expected result and the observed result.
- Summarise the walk in the PR body. The deploy walk covers every screen in the brief.

**Jira, per ticket (project CEA only).**
- **Status:** move the ticket to In Progress when its owner starts, to In Review when its draft PR opens, and to Done after the human merge. The coordinator does the last move.
- **Attachments:** attach the test evidence to the ticket through **Claude in Chrome**: the key screenshots, plus `commands.log` or an excerpt of it. The Jira MCP connector cannot attach images. Use Chrome only on `athapong.atlassian.net` and only for ticket CEA work.
- **Coverage comment:** after attaching, add a Jira comment that maps **every** acceptance criterion of the ticket to its evidence. Write one line per criterion: the criterion, the test name or command that proves it, the result (pass or fail, as observed), and the attachment that shows it. Name any criterion that is not covered and say why. Never claim a pass you did not observe.
- **Before attaching:** check every screenshot and log for secrets (`.env.local` values, tokens, passwords) and leave out anything that shows one.

**The coordinator** checks that each ticket has its attachments and a coverage comment covering every acceptance criterion before telling the operator that the PR is ready to merge.

## Hard limits

- Never force-push, and never push to `main`.
- Never run the worktree-cleanup or runtime-forensics playbooks on this machine.
- Never run `npm install` inside `.claude/skills/`.
- Local secrets live only in `.env.local`, which git ignores. Never create a `.env` file, never commit or force-add `.env.local`, and never print its values in output, logs or PR text. Add every new variable to `.env.example` with a placeholder value. On the demo machine a safety plugin blocks agents from reading or editing every `.env*` file, so ask the operator to add the variable by hand, giving its name and placeholder value.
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
