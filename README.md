# Campus Wallet (demo sandbox)

Starter repository for the CMU Roadshow live demo. **Simulated funds only**: no real money and no real users.

The product brief is in [docs/brief.md](docs/brief.md).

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
