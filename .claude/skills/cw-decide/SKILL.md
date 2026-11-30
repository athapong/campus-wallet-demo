---
name: cw-decide
description: Stage 1 (Decide) of the Campus Wallet workflow. Drafts backlog options from docs/brief.md and lets the operator pick the scope. Use only when the operator types /cw-decide.
argument-hint: <round, for example r3>
disable-model-invocation: true
---

# Stage 1: Decide

The agent drafts options. The operator picks the problem worth solving. No branches, tickets or code in this stage.

Round: `$ARGUMENTS`. If it is empty, ask the operator for the round name and stop.

1. **Open the segment.** Call `mark_chapter` with `V1 Decide`. Set `EVIDENCE_DIR=$HOME/cmu-roadshow-evidence/<round>` and create `$EVIDENCE_DIR/coordinator/`. If `$EVIDENCE_DIR/timeline.tsv` does not exist, write its header `time	round	ticket	event	detail`. Append a `segment-start` row and print `REC V1 Decide -`.
2. **Context before code.** Read `CLAUDE.md`, `docs/brief.md` and `.claude/skills/poteto-mode/SKILL.md` in full, then list the repository. Start the decision trail at `$EVIDENCE_DIR/coordinator/decisions.tsv` with `.claude/skills/show-me-your-work/scripts/log.sh`.
3. **Draft `docs/backlog.md`.**
   - The problem in one paragraph, in the brief's words.
   - Two or three scope options. For each: the features, the candidate stories (one line each), what it proves about the four rules, the risks, and the rough size in PRs.
   - Your recommendation and why, in two sentences.
   - Open product questions the brief leaves open (for example how a user starts a bill payment), each with your proposed answer.
4. **The operator decides.** Ask one question with the options (your recommendation first). Do not choose for the operator.
5. **Record the decision.** Add a `## Decision` section to `docs/backlog.md` with the pick and the operator's words. Log a `decide-picked` row in the timeline and a row in the decision trail. Leave `docs/backlog.md` uncommitted; `/cw-go` commits it with the plan.
6. **Close the segment.** Print `REC V1 Decide end` and tell the operator that the next command is `/cw-specify`.
