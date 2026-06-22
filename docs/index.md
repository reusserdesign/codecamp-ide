# codecamp-ide

In-browser HTML/CSS/JS editor for teaching beginners — the kind of tool you'd run
for a code camp. Self-hosted, single image, bring your own lessons.

## Demo

<video controls autoplay loop muted playsinline width="100%" style="max-width:960px;border-radius:8px;box-shadow:0 2px 16px rgba(0,0,0,.25)">
  <source src="assets/demo.webm" type="video/webm" />
  Your browser can't play embedded video — <a href="assets/demo.webm">download the demo clip</a>.
</video>

*Sign in, edit `index.html`, hit ▶ Run, and the sandboxed preview updates instantly.*

## What it is

- A live editor (CodeMirror) with an instant sandboxed preview, lesson picker,
  copy-paste snippets, and per-camper saved work.
- An instructor view to lock/unlock lessons and open, run, and fix any camper's
  project.
- Optional single sign-on alongside built-in email + password.

## Stack

- **Web:** Vite + React + TypeScript + Tailwind + CodeMirror 6 — built and
  embedded into the Go binary for production.
- **API:** Go (chi), Postgres via pgx. **Postgres is required** (no in-memory
  fallback).
- **DB:** lessons, assets, users, work, sessions, and locks all live in Postgres.
- **Lessons:** a `catalog.json` manifest + files. A neutral sample course ships
  embedded; bring your own with `SEED_SOURCE_DIR` — no rebuild needed.
- **Deploy:** one image, runs anywhere Postgres is reachable (Docker Compose,
  plain Kubernetes/k3s, the bundled Helm chart).

## Get going

```sh
ADMIN_EMAILS=you@example.com docker compose up --build
```

Then open <http://localhost:8080>. See [Getting started](getting-started.md).

!!! note "Project status"
    Maintained on a best-effort basis as a build-in-public project. Issues and
    PRs are welcome; there's no support SLA. Security reports: see
    [Security](security.md).
