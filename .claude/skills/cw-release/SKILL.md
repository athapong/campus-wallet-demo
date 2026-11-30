---
name: cw-release
description: Stage 4c of the Campus Wallet workflow, after the human merges the deploy PR. Watches the CI deploy to the self-hosted runner, smoke-tests the deployed app, walks every screen at 375x812 with GIF evidence, and writes the release summary to Jira. Use only when the operator types /cw-release.
disable-model-invocation: true
---

# Stage 4c: Deploy, smoke test and release evidence

The agent never deploys. CI deploys after the human merge; this stage proves what landed.

`R=$EVIDENCE_DIR/release`. Create `$R/ui`.

1. **Open the segment.** `mark_chapter` with `V8 Deploy`, a timeline row, and `REC V8 Deploy -`.
2. **Watch the deploy.** Find the deploy run for the merge commit (`gh run list --workflow deploy --limit 3`) and follow it with `gh run watch <id> --exit-status`. Append the output to `$R/commands.log`. If it fails, show the real log and stop: a failed deploy is shown, never hidden.
3. **Smoke test** against the deployed stack (`campus-wallet-deploy`), appending to `$R/commands.log`: `GET /healthz`, `GET /wallets/me` with `X-User-ID: stu-001`, and `GET http://localhost:3000` returns HTML.
4. **Deployed UI walk** at 375×812 in your own Chrome tab, covering every screen in the brief. Record GIFs of: top up; transfer over the balance (insufficient funds); a normal transfer; scan to pay; history showing all of it. Screenshot each state. Write `$R/ui/walk.md`.
5. **Jira.** Attach the deploy evidence to the deploy PR's ticket per `.claude/skills/cw-evidence/SKILL.md` and post its coverage comment. On the Epic (or the P0 ticket when there is no Epic), post a release summary: every ticket with its PR, merge SHA, agent verdict and human verification, the deploy run, and the smoke result.
6. **Release summary file.** Write `$EVIDENCE_DIR/release-summary.md` with the same table and the evidence paths. Leave a `Judge` section empty: the operator runs the held-out judge. Never look for, read or copy the judge.
7. Tag `main` locally `<round>/cp-deployed`, log it, print `REC V8 Deploy end`, and tell the operator to run the judge.
