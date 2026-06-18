# Deploy

The whole app is **one image** — the Go binary serves both the embedded web app
and `/api`. It runs anywhere it can reach a Postgres database.

Pre-built multi-arch images (amd64 + arm64) are published to
`ghcr.io/reusserdesign/codecamp-ide` — tags: `latest`, `vX.Y.Z`, branch, `sha`.

## Docker

```sh
docker run --rm -p 8080:8080 \
  -e DATABASE_URL='postgres://user:pass@host:5432/codecamp?sslmode=disable' \
  -e ADMIN_EMAILS=you@example.com \
  ghcr.io/reusserdesign/codecamp-ide:latest
```

The app migrates and seeds on first boot. To run migrations as a separate step,
run `app migrate` (and optionally `app seed`) and set `RUN_MIGRATIONS=false` on
the serving containers.

## Kubernetes (Helm)

A chart lives in [`deploy/helm`](https://github.com/reusserdesign/codecamp-ide/tree/main/deploy/helm).
**Bring your own Postgres** — the chart deploys the app only.

```sh
kubectl create secret generic codecamp-db \
  --from-literal=DATABASE_URL='postgres://...'

helm install codecamp ./deploy/helm \
  --set adminEmails=you@example.com \
  --set database.existingSecret=codecamp-db
```

A pre-install/pre-upgrade Job migrates and seeds before the pods roll, so
replicas never race to migrate on boot.

### Ingress

```sh
helm install codecamp ./deploy/helm \
  --set adminEmails=you@example.com \
  --set database.existingSecret=codecamp-db \
  --set ingress.enabled=true \
  --set ingress.className=nginx \
  --set 'ingress.hosts[0].host=codecamp.example.com' \
  --set 'ingress.hosts[0].paths[0].path=/' \
  --set 'ingress.hosts[0].paths[0].pathType=Prefix'
```

### Bring your own course

Run the public image with your own (private) curriculum — no custom image build.
Point the chart at a git repo containing a `catalog.json`; an initContainer
clones it and the seeder reads it via `SEED_SOURCE_DIR`:

```sh
helm install codecamp ./deploy/helm \
  --set adminEmails=you@example.com \
  --set database.existingSecret=codecamp-db \
  --set course.gitRepo=https://github.com/yourorg/your-course \
  --set course.gitRef=main
```

This is the intended production pattern: track the public image for the engine
and keep your curriculum in a separate (private) repo, injected at deploy time.

Serve over HTTPS behind your ingress/reverse proxy of choice. Nothing in the app
assumes a specific cluster or GitOps tooling.
