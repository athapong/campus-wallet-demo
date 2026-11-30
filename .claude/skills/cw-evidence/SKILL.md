---
name: cw-evidence
description: Capture and publish evidence for every acceptance criterion of one Campus Wallet Jira ticket - command logs, UI walk screenshots and GIFs at 375x812, an AC map, Jira attachments through Claude in Chrome, and an AC coverage comment. Use when cw-ticket or cw-release reaches its evidence step, or the operator types /cw-evidence <KEY>.
argument-hint: <Jira key>
---

# Evidence per acceptance criterion

The goal: a person who never saw the session can open the Jira ticket and check, criterion by criterion, what proves it. Never claim a result you did not observe.

`T=$EVIDENCE_DIR/<KEY>`. Use absolute paths throughout.

## 1. Command log

Every build, test, lint, smoke and CI command is already in `$T/commands.log` (see cw-ticket step 4). Check that each AC's proving command appears with its real output and exit code. Rerun anything missing at the current head.

## 2. UI walk (every ticket that changes the web app or the deploy)

If the ticket has no UI change, write `n/a: <reason>` in `$T/ui/walk.md` and skip to step 3.

1. Start the app from your branch in your own Compose project with your own ports (`docker compose -p cw-<key> ...`).
2. In Claude in Chrome, open your own tab and resize it to 375×812. Never close another session's tab.
3. For each AC with visible behavior:
   - Start a GIF recording (`gif_creator`), perform the flow, stop, and export it as `$T/ui/<ac>-<flow>.gif` (for example `ac2-transfer-insufficient-funds.gif`).
   - Screenshot each state you exercised as `$T/ui/<nn>-<screen>-<state>.png`: normal, success, error and empty.
4. Write `$T/ui/walk.md`: one row per step with the step, the expected result, the observed result and the file.
5. If the browser tools cannot find an element by its role and name, fall back to screenshots and coordinate clicks, and report the missing accessible name as a defect in the PR.
6. Stop your stack: `docker compose -p cw-<key> down -v`.

## 3. AC map

Write `$T/ac-map.md`:

| AC | Criterion | Proof (test, command or UI file) | Observed result and time | Attachment |
|---|---|---|---|---|

Every AC has a row. A row without observed proof says `NOT COVERED` and why.

## 4. Secret check

Search the logs for passwords, tokens, connection strings and `.env.local` values, and look at every screenshot and GIF. Leave out, or cut, anything that shows a secret. Never open `.env*` files to compare.

## 5. Attach to Jira through Claude in Chrome

1. Open `https://athapong.atlassian.net/browse/<KEY>` in your tab.
2. Use `find` to locate the hidden `input[type=file]`, then `file_upload` with the absolute paths: the key screenshots, every GIF, `ac-map.md`, and `commands.log` (or an excerpt under `$T/commands-excerpt.log` when it is long).
3. Never click "Add attachment": it opens a native file picker the agent cannot drive.
4. The page does not refresh. Confirm the attachments by reading the issue with the Jira MCP tool (the `attachment` field).

If Chrome is not connected or the upload fails, say so in the coverage comment and keep the files in `$T`. Do not pretend they are attached.

## 6. AC coverage comment (Jira MCP)

Post one comment with the Jira comment tool:

```text
AC coverage - <KEY> @ <short sha> (owner: <session name>)
AC1 - <criterion> - proof: <test name or command> - result: PASS (observed <time>) - attachment: <file>
AC2 - ...
Not covered: <none, or each AC and why>
Evidence folder: <T>
```

## 7. Record

Log one row in `$T/decisions.tsv` with the attachment list and the comment link.
