# Deploy

Campus Wallet is a demo sandbox with simulated funds. The deploy brings the Compose stack up on the demo machine. Only a human starts it, either by merging to `main` or by running the workflow by hand.

## How a deploy runs

The workflow `.github/workflows/deploy.yml` has two triggers:

- a push to `main`, which happens when a human merges a pull request;
- `workflow_dispatch`, which a human starts from the Actions tab.

It has one job. The job runs on the self-hosted runner labelled `campus-wallet-demo`. All runs share the concurrency group `deploy`, so a second run waits for the first to finish. A run is never cancelled by a newer one.

Only merged code deploys. The job is skipped unless the run is on `main`, so a manual run from another branch does nothing. A manual run may name an older commit in its `ref` input, and the job fails before deploying if that commit is not on `main`.

The job checks out the commit, then runs `scripts/deploy.sh`. The script does this:

1. Changes to the repository root.
2. Applies the defaults for its five inputs (see below).
3. Checks that the config file `ENV_SOURCE` is a readable regular file. If not, it prints the expected path and exits 1 before any Docker command.
4. Copies the config file to `.env.local` in the checkout with mode 600, unless `ENV_SOURCE` already is that file. It never prints the file.
5. Runs `docker compose up -d --build --wait --remove-orphans` as project `COMPOSE_PROJECT_NAME`. If that fails, it prints `docker compose ps -a` and the last 100 log lines of each service, then exits non-zero.
6. Runs every `scripts/smoke/*.sh` in name order against `http://127.0.0.1:<API_HOST_PORT>` and `http://127.0.0.1:<WEB_HOST_PORT>`. The first failing smoke script fails the deploy.
7. Prints one line naming the project and its URLs.

The script never runs `docker compose down` and never removes volumes. The named database volume persists across deploys. A rerun on the same commit rebuilds from cache, finds the containers up to date and leaves them running, so it is a no-op redeploy.

## Inputs

The script reads five environment variables. The workflow sets none of them, so a deploy uses the defaults.

| Variable | Default | Meaning |
| --- | --- | --- |
| `COMPOSE_PROJECT_NAME` | `campus-wallet-deploy` | Compose project name. It also names the database volume. |
| `ENV_SOURCE` | `$HOME/.config/campus-wallet-demo/.env.local` | Config file copied to `.env.local` in the checkout. |
| `API_HOST_PORT` | `8080` | Host port for the API, bound to 127.0.0.1. |
| `WEB_HOST_PORT` | `3000` | Host port for the web app, bound to 127.0.0.1. |
| `DB_HOST_PORT` | `5432` | Host port for PostgreSQL, bound to 127.0.0.1. |

## What the runner host must have

- A registered self-hosted GitHub Actions runner with the labels `self-hosted` and `campus-wallet-demo`.
- Docker with Compose v2.24 or newer. The Compose file uses `env_file` entries with `path` and `required`, and the script uses `--wait`.
- `bash` and `curl`.
- The config file at `$HOME/.config/campus-wallet-demo/.env.local` for the runner's user, with mode 600. It holds `POSTGRES_USER`, `POSTGRES_PASSWORD` and `POSTGRES_DB`. See `.env.example` for every variable.
- Host ports 8080, 3000 and 5432 free on 127.0.0.1.
- Network access for image builds to the Go module proxy and the npm registry.

Known host issue: on the current demo machine, Docker builds cannot reach the internet directly. Prime the BuildKit caches before the first deploy, or the image builds fail. This is a property of the host, not of the workflow.

## Rolling back

The preferred path is a revert pull request. A human merges it, and the push to `main` deploys the reverted code.

The fast path is a manual run: Actions > deploy > Run workflow, branch `main`, and `ref` set to the SHA of the last good commit. This deploys that commit without changing `main`. The next push to `main` deploys `main` again, so follow up with the revert pull request.

A rollback does not roll back the database. The volume keeps its data and its schema. Redeploying older code does not undo a schema change.

## Verifying the script without deploying

Run the script on another project name and other ports, with a throwaway config file:

1. Create a scratch directory outside the repository. Write a config file there with mode 600 that holds throwaway values for `POSTGRES_USER`, `POSTGRES_PASSWORD` and `POSTGRES_DB`.
2. From the repository root, run:

   ```sh
   COMPOSE_PROJECT_NAME=cw-4-verify API_HOST_PORT=28004 WEB_HOST_PORT=23004 DB_HOST_PORT=25404 ENV_SOURCE=/path/to/throwaway.conf scripts/deploy.sh
   ```

   It must exit 0 with every smoke script passing.
3. Run the same command again. It must also exit 0. This is the no-op redeploy.
4. Tear the stack down and remove its volume:

   ```sh
   docker compose -p cw-4-verify down -v
   ```

The script overwrites `.env.local` in the checkout with the throwaway file. Restore your own copy afterwards if you use one for `scripts/dev-stack.sh`.

## Who runs it

Only CI runs the deploy, after a human merges to `main`, or a human starts it with `workflow_dispatch`.

Agents never run the deploy and never trigger the workflow. Agents never use project `campus-wallet-deploy` or ports 3000, 8080 and 5432. Agents never touch the runner's config directory `$HOME/.config/campus-wallet-demo/`.
