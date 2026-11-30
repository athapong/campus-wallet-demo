---
name: cw-merged
description: Stage 4b of the Campus Wallet workflow, after the operator merges one PR at Gate 2. Closes the ticket, retargets stacked PRs, reruns their CI and names the next PR to merge. Use only when the operator types /cw-merged <PR number>.
argument-hint: <PR number>
disable-model-invocation: true
---

# Stage 4b: After a human merge

1. **Confirm the merge.** `gh pr view $ARGUMENTS --json state,mergedAt,mergeCommit,headRefName,baseRefName`. If it is not merged, say so and stop. `mark_chapter` with `V7 Merge #<n>` and print `REC V7 Merge #<n>`.
2. **Close the ticket.** Move its Jira Story to Done and comment the merge commit SHA and the PR link.
3. **Retarget the stack.** For each open PR whose base is the merged branch: `gh pr edit <m> --base main`, then `gh pr close <m>` and `gh pr reopen <m>` to get fresh CI against `main`. Never delete the merged branch now.
4. **Checkpoint.** Fetch `main`, tag it locally `<round>/cp-<Pn>-merged`, and log `merge` and the tag in the timeline and `tickets.tsv`.
5. **Next.**
   - If tickets became ready, tell the operator to type `/cw-go` for the next wave.
   - Name the next PR in landing order (deploy PR last) and check it against the five ready-to-merge conditions in CLAUDE.md, at its current head. List what is missing, if anything.
   - If the operator called this a stage checkpoint round and only the deploy PR is left, write `$EVIDENCE_DIR/stage-handoff.md` (the PR left, its diff summary, its evidence and verification links, and the exact commands for the live part) and stop.
6. **After the last merge,** list the merged feature branches and give the operator the command to delete them. A safety plugin blocks agents from deleting remote refs. Then tell the operator the next command is `/cw-release`.
7. Print `REC V7 Merge #<n> end`. Never merge.
