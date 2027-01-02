# Kartonko

Image board: upload, tag, search and collect images on boards. Shared
instructions for every coding agent. `CLAUDE.md` only imports this file.

## Layout

| Path | What | Stack |
|---|---|---|
| `backend/` | HTTP API (`cmd/`) and embedding worker (`cmd/worker/`) | Go, Gin, GORM, PostgreSQL |
| `frontend/` | Web app | Next.js App Router, React, Tailwind |
| `embeddings/` | Text and image embedding API, vectors in Qdrant | Python, FastAPI, PyTorch |
| `tgbot/` | Telegram bot | Go |
| `extension/` | Chrome extension, see its `README.md` | TypeScript, WXT |
| `deploy/` | Compose files, nginx, SQL to run by hand | Docker |

- `backend/internal/<domain>/` holds models, repositories and services. HTTP
  handlers are in `backend/internal/api/<domain>/`, wired in `api/app.go`.
- Images are stored in Garage (S3). An upload saves metadata and an embedding
  job together; the worker embeds the image later.
- Search syntax and embedding setup: `README.md`. Plans: `TODO.md`.
- Why things are the way they are: `docs/decisions/`. Read the relevant ones
  before changing search, embeddings or the data model.

## Commands

Go and npm may be missing on the host, so these use the dev images. Run them
from the repository root.

```sh
# Dev stack (add -f compose.cpu.yml after compose.dev.yml without an NVIDIA GPU)
cd deploy && docker compose -f compose.dev.yml up -d

# Backend: vet and unit tests
docker exec backend sh -c 'go vet ./... && go test $(go list ./... | grep -v integration_tests)'

# Backend: integration tests, which start their own PostgreSQL
docker run --rm --network host -v /var/run/docker.sock:/var/run/docker.sock \
  -v "$PWD/backend:/app" -w /app deploy-backend go test ./internal/integration_tests/...

# Frontend: types, tests, lint
docker exec frontend npx tsc --noEmit
docker exec frontend npx --yes tsx --test lib/searchLanguage.test.ts lib/keyHints.test.ts lib/discover/feed.test.ts lib/gallery/memory.test.ts lib/gallery/newest.test.ts lib/image/uploadBatches.test.ts lib/image/uploadSession.test.ts lib/image/droppedLink.test.ts
docker exec frontend npx eslint app components hooks lib

# Telegram bot
docker run --rm -v "$PWD/tgbot:/app" -w /app golang:1.26.0 sh -c 'go vet ./... && go test ./...'

# Browser extension: types, tests, build
docker run --rm -u "$(id -u):$(id -g)" -e HOME=/tmp -v "$PWD:/repo" -w /repo/extension \
  node:24-alpine sh -c 'npm ci && npm run check && npm test && npm run build'
```

ESLint already reports 4 errors (2026-12-23); do not add more. If `tsc` cannot
find `orval`, `node_modules` is outdated: run `npm ci` in `frontend/`.

`embeddings/` has no tests.

## Generated files

Never edit these by hand: `backend/docs/`, `backend/internal/*/mocks/`,
`frontend/lib/api/openapi.json`, `frontend/lib/api/generated/`.

After changing handler annotations, DTOs or mocked interfaces, run
`./generate.sh`. It needs Go, `mockery` v3.9.2, `swag` v1.16.6, npm, and packages
installed in `backend/tools/openapi` and `frontend`. Commit the results together
with the change.

## Rules

- **`deploy/deploy.sh` deploys to production.** Run it only when asked. Pushing does
  not deploy. Work on `dev` or a branch from it.
- `deploy/.env` holds secrets: never commit or print it. New variables go into
  `deploy/template.env` and both `compose.yml` and `compose.dev.yml`.
- User-facing text goes into all of `frontend/messages/{en,mk,rue}.json`.
- The Cyrillic table in `backend/internal/ranking/normalize.go` and
  `frontend/lib/sanitizeName.ts` must stay in sync.
- After changing the embedding model, all images must be embedded again
  (`deploy/reembed.sql`).
- Commit messages: short lowercase summary, then why if it is not obvious.

## Working in parallel

- One agent per worktree and branch. A single task can use the main checkout.
- Split by folder. Only one agent at a time changes the API or runs
  `./generate.sh`; merge that before starting frontend work that needs it.
- Only one dev stack can run: container names and ports are fixed. It mounts the
  checkout it was started from, so `docker exec` checks that checkout, not your
  worktree. In a worktree, use `docker run` with your own path as above.
- Do not restart, rebuild or stop the shared stack without asking.
- `deploy/.env` and `node_modules` are not in new worktrees.
- Leave changes you did not make alone, and stage files by name.

## Keeping this useful

- Add a rule here when an agent gets something wrong twice. Remove outdated ones.
- Record a decision in `docs/decisions/` when the reason is not clear from the
  code. Keep task progress out of this file.
