# Getting started

## Quick start (Docker)

Build and run the whole stack — app + Postgres — with one command:

```sh
ADMIN_EMAILS=you@example.com docker compose up --build
```

The app migrates the DB and seeds the embedded sample course on first boot, then
serves on <http://localhost:8080>. Sign in with the email you set in
`ADMIN_EMAILS` for the instructor view; any other email registers as a camper.

## Using a published image

Pre-built multi-arch images (amd64 + arm64) are published to GHCR:

```sh
docker run --rm -p 8080:8080 \
  -e DATABASE_URL='postgres://user:pass@host:5432/codecamp?sslmode=disable' \
  -e ADMIN_EMAILS=you@example.com \
  ghcr.io/reusserdesign/codecamp-ide:latest
```

## Local development

Run Postgres in Docker and the API + web dev server on the host.

**Database only:**

```sh
docker compose up -d db
```

**API** (Postgres required; first run self-seeds the sample course):

```sh
cd api
go mod tidy
DATABASE_URL='postgres://codecamp:codecamp@localhost:5432/codecamp?sslmode=disable' \
ADMIN_EMAILS='you@example.com' \
go run ./cmd/api
```

Listens on `:8080`. Subcommands:

- `go run ./cmd/api migrate` — run migrations only
- `go run ./cmd/api seed` — migrate + load lessons/assets (add `--force` to
  overwrite existing lessons, discarding instructor edits)
- `go run ./cmd/api set-password <email> <password>` — out-of-band password reset

**Web:**

```sh
cd web
npm install
npm run dev
```

Vite dev server runs on `:5173` and proxies `/api` to `:8080`. In production the
Go binary serves the built web itself — Vite is dev-only.

## Tests

```sh
cd api && go test ./...
```
