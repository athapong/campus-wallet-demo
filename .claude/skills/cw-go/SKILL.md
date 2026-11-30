---
name: cw-go
description: Stage 3a of the Campus Wallet workflow, after Gate 1. The first run commits the docs PR and creates the Jira Stories in CEA via MCP. Every run starts one owner sub-session per ticket that is ready. Use only when the operator types /cw-go.
argument-hint: (none; type it again for each wave)
disable-model-invocation: true
---

# Stage 3a: Tickets and owner sub-sessions

You are the coordinator. You never write application code.

Precondition: the timeline has a `gate1-approved` row. If not, say Gate 1 is still open and stop.

## First run (no `$EVIDENCE_DIR/coordinator/tickets.tsv` yet)

1. **Open the segment.** `mark_chapter` with `V3 Tickets`, a `segment-start` row, and `REC V3 Tickets -`.
2. **Docs PR (P0).** On branch `claude/p0-design-plan` off `main`, commit `docs/backlog.md`, `docs/design.md` and `docs/plan.md`, push, and open a draft PR `docs(plan): Campus Wallet design and plan (<round>)`. Ask the operator to review and merge it now, before wave 1, so every owner branches from a `main` that has the plan.
3. **Jira via MCP** (site `athapong.atlassian.net`, project `CEA` only):
   - If the project has an Epic type, create one Epic `Campus Wallet MVP (<round>)`.
   - Create one Story per PR in `docs/plan.md`, P0 included, under the Epic when one exists. Summary `<Pn>: <title>`. Labels `cw-<round>` and `pstack`.
   - Description, in this order: Context (one paragraph), Scope (the files the plan allows), Out of scope, Acceptance criteria (`AC1..ACn` in Given/When/Then, copied from the plan), Evidence expected per AC, Depends on, and links to `docs/design.md` and the plan section on `main`.
   - Read every created issue back with JQL `project = CEA AND labels = cw-<round>` and check the ACs match the plan.
   - Write `$EVIDENCE_DIR/coordinator/tickets.tsv` with `pr	key	depends_on	wave	status`, and post the key mapping as a comment on the P0 PR. One timeline row per ticket.
4. Print `REC V3 Tickets end`.

## Every run (one wave)

5. **Find ready tickets.** A ticket is ready when it has not started and each PR it depends on is merged, or verified green when the plan stacks it on that PR (Autopilot-stack rule). Wait for P0 to merge before wave 1.
6. **Start one owner sub-session per ready ticket** with the session tool: a new worktree, the same model and effort as this session, and the ticket key as its name. Its first message is exactly:

   ```text
   Read .claude/skills/poteto-mode/worker.md before anything else. Then read CLAUDE.md and .claude/skills/cw-ticket/SKILL.md and follow cw-ticket for <KEY>.
   Round <round>. EVIDENCE_DIR=<absolute path>. Base branch: <main, or the parent PR branch when stacked>.
   Overrides, in so many words: open the PR as a draft; plan the ticket in Plan Mode and wait for the operator's approval before writing code; never merge.
   ```
   If the session tool is not available or refuses, stop and tell the operator. Do not fall back to subagents.
7. Log `subsession-started` per ticket in the timeline and `tickets.tsv`. Tell the operator which sessions started, which tickets wait on what, and suggest putting the active sessions in split view.
8. **While owners work,** when an owner reports a draft PR, follow `.claude/skills/cw-verify/SKILL.md` for its ticket without waiting to be asked. Answer owners that are blocked. When a wave's PRs are merged, tell the operator to type `/cw-go` for the next wave.
