# Campus Wallet (demo sandbox)

Demo repository for the CMU Roadshow talk "Beyond Vibe Coding". **Simulated funds only**: no real money and no real users.

The product brief is in [docs/brief.md](docs/brief.md). The agent workflow and its rules are in [CLAUDE.md](CLAUDE.md).

## Workflow

The app is built by Claude Code with pstack (`.claude/skills/`), in four stages with two human gates:

| Stage | Command | Human gate |
|---|---|---|
| Decide | `/cw-decide <round>` | picks the scope |
| Specify | `/cw-specify` | Gate 1: approves the plan in Plan Mode |
| Build | `/cw-go`, then `/cw-ticket <KEY>` in each owner session | approves each ticket plan |
| Verify | `/cw-verify <KEY>`, `/cw-merged <PR>`, `/cw-release` | human verification in Jira, Gate 2: merges each PR |

## Local configuration

Local settings and passwords live in `.env.local`, which git ignores. `.env.example` lists every variable with a placeholder. Create your copy once and set your own values:

```bash
cp .env.example .env.local
```

Do not use a `.env` file and never commit `.env.local`.

## Start the database

```bash
docker compose up -d db
```
