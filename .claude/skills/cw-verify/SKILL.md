---
name: cw-verify
description: Stage 4a of the Campus Wallet workflow, run by the coordinator when an owner reports a draft PR. Runs the independent ac-verifier agent at the PR head, routes failures back to the owner, then asks a human to verify each acceptance criterion in Jira. Use when the operator types /cw-verify <KEY> or an owner reports its draft PR.
argument-hint: <Jira key> [PR number]
---

# Stage 4a: Independent verification, then human verification

A PR is checked twice by someone who did not write it: first the `ac-verifier` agent, then a person. Neither trusts the owner's summary.

1. **Open the segment.** `mark_chapter` with `V6 Verify <KEY>`, a timeline row, and `REC V6 Verify <KEY>`.
2. **Gather.** The PR number and head SHA (`gh pr view <n> --json number,headRefName,headRefOid,baseRefName,isDraft,statusCheckRollup`), the CI state, the ticket's ACs and the owner's latest AC coverage comment (Jira MCP), and `$EVIDENCE_DIR/<KEY>/`.
3. **Run `ac-verifier`.** Spawn the `ac-verifier` agent with only the facts: key, PR number, branch, head SHA, `EVIDENCE_DIR`, the repository path. Do not pass your own view of whether it works.
4. **Check its receipts.** Read `$EVIDENCE_DIR/<KEY>/verify/verdict-<sha7>.md`. Rerun one of its commands yourself and compare.
5. **On FAIL or UNPROVEN:** send the findings to the owner sub-session (SendMessage with its session id). When the owner reports a new head, verify again: a full run for new behavior, otherwise one verifier at the new head.
6. **On PASS: human verification.** The verifier has posted `Independent verification (agent)` on the ticket. Tell the operator who verifies, and give them this checklist:
   - Open `https://athapong.atlassian.net/browse/<KEY>`.
   - For each AC: open its attachment and see the behavior; open the PR diff and find the test that proves it; check the test asserts what the AC says.
   - Check that the diff stays inside the ticket's scope.
   - Post this comment in Jira, in your own name:

   ```text
   HUMAN VERIFIED <KEY> @ <sha7> by <name>
   AC1 OK | NOT OK - <note>
   AC2 ...
   Decision: accept | send back
   ```
7. **Read the human verdict** with the Jira MCP comment tool. On `send back`, route the notes to the owner as in step 5. On `accept`, log `human-verified` in the timeline.
8. **Ready for Gate 2** only when all five hold at the same head: CI green, evidence attached, the owner's coverage comment, the agent PASS, and the human accept. Then tell the operator `PR #<n> (<KEY>) is ready for Gate 2`, with the merge order, and print `REC V6 Verify <KEY> end`. Never merge.
