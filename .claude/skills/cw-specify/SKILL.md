---
name: cw-specify
description: Stage 2 (Specify) of the Campus Wallet workflow. Designs every layer with pstack, asks the operator only the product questions no run can settle, writes the multi-phase plan with acceptance criteria per PR, then presents it in Plan Mode for Gate 1. Use only when the operator types /cw-specify.
disable-model-invocation: true
---

# Stage 2: Specify, ending at Gate 1

You own the design and the plan, not the code. This stage ends with the operator's approval in Plan Mode. Nothing after it runs without that approval.

Preconditions: `docs/backlog.md` has a `## Decision` section, and `$EVIDENCE_DIR/timeline.tsv` exists. If either is missing, tell the operator to run `/cw-decide` and stop.

1. **Open the segment.** `mark_chapter` with `V2 Specify`, a `segment-start` timeline row, and `REC V2 Specify -`.
2. **Design every layer** with pstack (`poteto-mode` Feature playbook steps 1 and 2, the `architect` skill):
   - Data model: PostgreSQL schema, the ledger, idempotency records and seed data.
   - Go core: the money use cases, the store port with `InTx(ctx, fn) error`, the in-memory fake and the PostgreSQL adapter, and the error mapping.
   - HTTP API exactly as the brief's contract.
   - React web app: screens, routing, state, API client, money formatting, accessible names for automation.
   - Docker Compose, PR CI and the deploy workflow.
   - The test strategy per brief rule, including the forced credit failure that proves rollback and the concurrency test against real PostgreSQL.
   Where a choice is real (for example the locking strategy or where idempotency results are stored), use the `arena` skill. Where a run can settle a fork, prototype it in a scratch folder outside the repository per `poteto-mode/playbooks/prototype.md` and keep its output in `$EVIDENCE_DIR/coordinator/`. Write the result to `docs/design.md`.
3. **Refine.** Run the `interrogate` skill on `docs/design.md`. Fix what survives. Then ask the operator only the product questions no run can settle, in one question set of at most four. Record the answers under `## Decisions` in `docs/design.md`.
4. **Plan.** Run the Multi-phase plan playbook into `docs/plan.md`:
   - What changes, the PR ids in landing order, and the dependency graph with waves. P0 is this docs PR and lands first. The deploy PR lands last.
   - The files each PR may touch. PRs in the same wave touch disjoint files.
   - Per PR: depends on, files, the one change, the result you see, and the unit, live and perf verification boxes.
   - Per PR: acceptance criteria `AC1..ACn` in Given/When/Then, each naming its proof: the test to be written, a UI walk with a GIF, or a command.
   - A traceability table: brief rule, then PR, then AC.
5. **Gate 1 in Plan Mode.** Call `EnterPlanMode`. Present, with `ExitPlanMode`, a summary: the scope picked, the PR list with waves and dependencies, the AC count per PR, the traceability table, the risks, and what stays unproven, with the paths of `docs/design.md` and `docs/plan.md`. Log `gate1-reached` in the timeline.
   - If the operator approves, log `gate1-approved` with their words and print `REC V2 Specify end`. Tell the operator the next command is `/cw-go`.
   - If the operator asks for changes, revise the documents and present again.
6. Do not create Jira tickets, branches, commits or application code in this stage.
