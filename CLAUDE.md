# Campus Wallet: agent instructions

`docs/brief.md` is the source of truth for scope, rules, architecture and the API contract. This is a sandbox with **simulated funds only**. Never connect it to real payment systems, real users or production data.

## Workflow: Decide, Specify, Build, Verify

Work runs in four stages with two human gates. Each stage has a project skill, so the operator starts it with one short command. The engineering method inside every stage is pstack: read `.claude/skills/poteto-mode/SKILL.md` in full at the start of a session and follow it, with the overrides in "pstack in this repository" below. Those overrides take precedence over pstack's own defaults.

| Stage | Command | Agent | Human |
|---|---|---|---|
| 1 Decide | `/cw-decide` | Drafts backlog options from the brief (`docs/backlog.md`) | Picks the scope |
| 2 Specify | `/cw-specify` | Designs every layer, asks product questions, writes the multi-phase plan, then presents it in Plan Mode | **Gate 1:** approves the plan |
| 3a Tickets | `/cw-go` | Creates one Jira Story per planned PR in CEA via MCP, then starts one owner sub-session per ready ticket | Types `/cw-go` again for each next wave |
| 3b Build | `/cw-ticket <KEY>` (owner sub-session) | Pulls the ticket via MCP, plans it in Plan Mode, tests first, builds in small steps, reviews its own diff, captures evidence per AC, opens a draft PR | Approves each ticket plan; reads the diff |
| 4a Verify | `/cw-verify <KEY>` | Runs the independent `ac-verifier` agent and posts its verdict to Jira | Checks the evidence in Jira and writes the human verification comment |
| 4b Merge | `/cw-merged <PR>` | Retargets stacked PRs, reruns CI, moves the ticket to Done, names the next PR | **Gate 2:** reads the diff and merges one PR at a time |
| 4c Release | `/cw-release` | Watches the deploy, smoke-tests, walks the deployed UI, writes the release summary | Runs the held-out judge |

### Gates

- **Gate 1.** After the plan, stop. Do not create Jira tickets, branches or application code until the operator approves the plan in Plan Mode or types "go" in so many words.
- **Ticket plan.** Every owner plans its ticket in Plan Mode and waits for the operator to approve it before writing code.
- **Gate 2.** Never merge. A human approves and merges every PR. Deploys happen only through CI after a human merge. Never deploy from the agent.
  - The operator merges **one PR at a time** and never with `--delete-branch` (lesson from rehearsal R1, where back-to-back merges closed stacked PRs).
  - Before each merge, the coordinator retargets the PRs stacked on the last merged PR to `main`, closes and reopens each one to get fresh CI, and confirms that the next PR's base is `main` and its CI is green.
  - The coordinator deletes feature branches only after the last merge.
  - The deploy PR merges **last**, so the first deploy ships the whole app.
- **Ready to merge** needs all five: CI green at the head, evidence attached in Jira, the owner's AC coverage comment, a PASS from `ac-verifier` at that head, and the human verification comment in Jira. The coordinator never calls a PR ready to merge while any one is missing.

### Sessions

- The session that runs `/cw-specify` and `/cw-go` is the **coordinator**. It tracks every sub-session, reviews each diff, runs verification and babysits CI. It never writes application code.
- Each ticket's owner is a **separate Claude Code session** in its own worktree and branch (`claude/<key>-<slug>`), started on the same model and effort as the coordinator, so the operator can watch and steer each one. If this environment cannot start sessions, stop and tell the operator. Do not fall back to subagents silently.
- A sub-session can only be started on a turn the operator typed. A turn woken by another session's report cannot start sessions, so the operator types `/cw-go` for each wave.

### Recording markers

The operator records the screen in segments. Make every segment easy to find and cut.
- At the start of every stage, call the chapter tool (`mark_chapter`) with the segment id and stage, for example `V3 Tickets`, and append a `segment-start` row to `timeline.tsv`.
- Print one line `REC <segment> <stage> <ticket or ->` when a stage starts and when it ends, so the operator can cut the video at that line.
- Never present a replay or a rehearsal result as live.

## pstack in this repository

pstack (`.claude/skills/`, upstream `cursor/plugins` at `4d5593e`, MIT, see `.claude/pstack-LICENSE`) was written for Cursor. These overrides apply in so many words to every agent and sub-session, including any agent that reads `poteto-mode/worker.md`:

1. **Draft PRs.** Open every PR as a draft (`gh pr create --draft`). This overrides "Open every PR ready for review, never as a draft" in `worker.md` and "Open PRs ready" in `playbooks/opening-a-pr.md`. A hook blocks non-draft PRs.
2. **Playbooks.** Use Multi-phase plan, Feature, Autopilot-stack and Babysit. Never use Autopilot-full, Shipping, Worktree cleanup or Runtime forensics. Owners are Claude Code sub-sessions, not Cursor cloud agents.
3. **Questions.** The coordinator may ask the operator product questions during `/cw-specify`. Owners use Plan Mode (EnterPlanMode, then ExitPlanMode) for the ticket plan approval. This overrides "Never call a tool that shows a person a question" in `worker.md` for those two cases only.
4. **Models.** pstack's model slugs (`claude-opus-5-5-xhigh-fast` and similar) are Cursor slugs and the Agent tool rejects them. Every pstack role runs on `model: opus`. Panels (`arena`, `interrogate`, `swarm`) use three independent fresh-context Opus runs. Do not run `/setup-pstack`.
5. **Missing Cursor tools.** `cursor-team-kit` is not installed. In place of `/deslop`, run `/simplify` on code and the `unslop` skill on prose. In place of `control-ui`, drive the React web app with Claude in Chrome at 375×812. In place of `control-cli`, run the command and capture its output.
6. **Babysit.** Never run `poteto-mode/scripts/watch-pr` (it installs packages inside the skill folder). Use `gh pr checks <n> --watch` and `gh pr view <n>`.
7. **Decision trail.** Keep the `show-me-your-work` trail at `$EVIDENCE_DIR/<ticket>/decisions.tsv` (the coordinator uses `$EVIDENCE_DIR/coordinator/decisions.tsv`) with `.claude/skills/show-me-your-work/scripts/log.sh`.

## Evidence and Jira

Every step leaves evidence that a person can check later, and every ticket shows how each acceptance criterion is proven. The `/cw-evidence` skill has the exact procedure.

**Where evidence lives.** Outside the repository, under `$EVIDENCE_DIR`, default `~/cmu-roadshow-evidence/<round>/`. The operator names the round in `/cw-decide` (for example `r3`). Never commit evidence.
- `<ticket>/commands.log`: every build, test, lint, smoke and CI command with its real output, appended with `tee -a`. Strip nothing except secrets.
- `<ticket>/ui/`: screenshots `<nn>-<screen>-<state>.png`, GIF recordings `<ac>-<flow>.gif`, and `walk.md`.
- `<ticket>/ac-map.md`: one row per acceptance criterion with its proof.
- `<ticket>/verify/`: the `ac-verifier` output.
- `timeline.tsv` (coordinator only): `time	round	ticket	event	detail`, one row per event (segment start, gate reached or approved, sub-session started, PR opened, CI result, verification, merge, deploy, checkpoint tag).

**Jira, per ticket (project CEA on `athapong.atlassian.net` only).**
- Never touch another Jira project (including SCRUM) or Confluence. Never use destructive Jira operations.
- **Status:** In Progress when the owner starts, In Review when its draft PR opens, Done after the human merge (the coordinator does the last move). If the workflow has no In Review status, keep In Progress and add the label `in-review`.
- **Attachments:** attach key screenshots, the GIF of each UI flow and `commands.log` (or an excerpt) through **Claude in Chrome**, because the Jira connector cannot attach files. Use your own tab, never close another session's tab, and only use Chrome on `athapong.atlassian.net` for CEA work and on `localhost` for the app.
- **AC coverage comment:** one line per acceptance criterion: the criterion, the test or command that proves it, the observed result, and the attachment that shows it. Name any criterion that is not covered and why. Never claim a pass you did not observe.
- **Before attaching,** check every screenshot, GIF and log for secrets (`.env.local` values, tokens, passwords) and leave out anything that shows one.

## Hard limits

- Never push to `main`, never merge, never mark a PR ready for review. Never force-push, except `git push --force-with-lease` on your own feature branch when a restack needs it. Hooks enforce these.
- Never run `npm install`, `bun install` or similar inside `.claude/skills/`.
- Local secrets live only in `.env.local`, which git ignores. Never create a `.env` file, never commit or force-add `.env.local`, and never print its values. Add every new variable to `.env.example` with a placeholder. A safety plugin blocks agents from reading or editing any `.env*` file, so ask the operator to add the variable by hand, giving its name and placeholder value.
- Never weaken, skip or delete a test assertion to make a test pass. Report the exact command output, including failures.

## Engineering rules

- Money is integer satang end to end, in Go, SQL and the web app. No floating point for money anywhere; format baht only at display time.
- Follow the architecture in the brief: handlers and SQL adapters hold no business rules; one core owns every money rule and its store port with `InTx(ctx, fn) error`; an in-memory fake and a PostgreSQL adapter implement the port.
- Prove the four rules with automated tests against real PostgreSQL, plus a forced credit failure that proves rollback.
- React: give every interactive element an accessible role and name (a real `<button>`, a `<label>` for each input), so browser automation and screen readers find it by name and not only by pixels.
- `golangci-lint` v2 is installed. Run `golangci-lint run ./...`, `go vet ./...`, `go test -race ./...` and the web app's lint, type check and tests before opening a PR, and make CI run them too.
- Once the project has build, test and lint commands, list them in this file.

## Commands

### Go

Run from the repository root. CI (`.github/workflows/ci-go.yml`) runs the same checks.

```bash
gofmt -l .                       # must print nothing
go vet ./...
golangci-lint run ./...          # v2, config in .golangci.yml
go test -race ./...
go test -race -run 'TestRules' -v ./internal/wallet/memstore/...   # the rule suite on the in-memory fake
```

The shared rule suite lives in `internal/wallet/storetest`. Each store adapter runs it with `storetest.Run(t, newHarness)`.

## CI and deploy

- Pull-request CI runs on GitHub-hosted runners (`runs-on: ubuntu-latest`). Never run a `pull_request` job on the self-hosted runner.
- Only the deploy job uses the self-hosted runner on the demo machine: `runs-on: [self-hosted, campus-wallet-demo]`, triggered by `push` to `main` (after a human merge) or `workflow_dispatch`.
- The deploy job takes its configuration from the runner host: it copies `$HOME/.config/campus-wallet-demo/.env.local` into the checkout. Never put secrets in workflow files or repository secrets.
- The deployed stack runs as Docker Compose project `campus-wallet-deploy` and owns host ports 8080 (API) and 3000 (web).
- Several sub-sessions run at once on one machine. Give each worktree's local stack its own Compose project name and host ports, so stacks never collide with each other or with the deployed stack.
- Tag the commit on `main` at each milestone with a lightweight local tag `<round>/cp-<step>` and record it in the timeline. Push tags only when the operator asks.
