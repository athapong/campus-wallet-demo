---
name: cw-ticket
description: Stage 3b of the Campus Wallet workflow, run by one owner sub-session per Jira ticket. Pulls the ticket via MCP, plans it in Plan Mode, builds it test first in small steps, runs every check, reviews its own diff, captures evidence per acceptance criterion and opens a draft PR. Use when the operator types /cw-ticket <KEY> or a coordinator kickoff names this skill.
argument-hint: <Jira key, for example CEA-24>
---

# Stage 3b: Build one ticket

You own ticket `$ARGUMENTS` from plan to a green draft PR with evidence. You never merge, never push to `main`, and never mark the PR ready.

## 0. Context

- Read `.claude/skills/poteto-mode/worker.md`, `.claude/skills/poteto-mode/SKILL.md`, `CLAUDE.md`, `docs/brief.md`, `docs/design.md` and your PR's section of `docs/plan.md`. The CLAUDE.md overrides win over pstack defaults.
- Set `T=$EVIDENCE_DIR/<KEY>` and create `$T/ui` and `$T/verify`. Start `$T/decisions.tsv` with `.claude/skills/show-me-your-work/scripts/log.sh`.
- `mark_chapter` with `V4 Build <KEY>` and print `REC V4 Build <KEY>`.

## 1. Pull the ticket via MCP

Read the issue with the Jira tool: its acceptance criteria, dependencies and allowed files. Move it to In Progress. Comment `Owner session started on branch <branch> at <sha>`.

## 2. Plan the ticket in Plan Mode

Call `EnterPlanMode`. Read the code you will touch. Then present with `ExitPlanMode`:
- the data shape first (types, signatures, the structure that holds the rules);
- the files you will change, inside the plan's allowed list;
- one test per AC, by name (`TestTransfer_InsufficientFunds_NoWrites` for AC1, and so on), and whether it runs on the fake, on PostgreSQL, or in the web app's test runner;
- the evidence per AC (test output, UI walk GIF, command);
- your local stack's Compose project name `cw-<key>` and its free host ports.

Wait for the operator. If they ask for changes, revise and present again.

## 3. Build, tests first, in small steps

Follow the pstack Feature playbook. For each AC, in order:
1. Write the test. Run it and keep the failing output in `$T/commands.log`. This is the proof that the test can fail.
2. Write the smallest change that makes it pass. Run it green.
3. Commit with the key and AC in the message, for example `feat(core): reject insufficient funds with no writes (CEA-24 AC1)`.

Use `architect` for any shape across a function boundary. You may delegate code to `poteto-agent` subagents; you review their diff and own it.

## 4. Run every check

Append each command with a header line to `$T/commands.log`, for example:

```bash
{ printf '\n### %s %s $ %s\n' "$(date -u +%FT%TZ)" "$(git rev-parse --short HEAD)" "go test -race ./..."; go test -race ./... 2>&1; echo "exit=$?"; } | tee -a "$T/commands.log"
```

Go: `gofmt -l .`, `go vet ./...`, `golangci-lint run ./...`, `go test ./...`, `go test -race ./...`, and the integration tests against PostgreSQL in your own stack. Web: the lint, type check, test and production build commands listed in CLAUDE.md (for example `npm run lint`, `npm run typecheck`, `npm test`, `npm run build`). Run what applies to your files. Report failures exactly as printed.

## 5. Review your own diff

Read `git diff main...HEAD` in full (or against your base branch when stacked). Check: only the planned files changed; no assertion removed, weakened or skipped; no secrets; money stays integer satang; no business rules in handlers or adapters. Run `/simplify` on the code and the `no-comments` skill. Rerun the checks after any change.

## 6. Evidence per AC

Follow `.claude/skills/cw-evidence/SKILL.md` for `<KEY>`: the UI walk with GIFs, `ac-map.md`, the Jira attachments and the AC coverage comment.

## 7. Draft PR

Push your branch and open the PR with `gh pr create --draft`, base `main` or your parent branch. Title `type(scope): subject (<KEY>)`. Body under 40 lines with `## Why`, `## What changed`, `## Scope`, `## Tradeoffs`, `## Blast Radius`, `## Verification`. Verification holds the AC table (AC, proof, result) and the evidence folder path, and links the Jira ticket. Move the ticket to In Review and comment the PR link on it.

## 8. CI to green

Babysit with `gh pr checks <n> --watch`. Fix only your own failures, with new commits. Append the CI result to `$T/commands.log`. If the evidence changed, update the attachments and post a new coverage comment for the new head.

## 9. Hand off

Report to the coordinator: PR number, head SHA, CI state, the AC table, the evidence path, and anything unproven. Print `REC V4 Build <KEY> end`. Then stop: after the handoff, push only on the operator's or coordinator's go.
