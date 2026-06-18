# codecamp-ide Helm chart

Deploys the single app image. **Bring your own Postgres** — the chart does not
provision a database.

## Install

Minimal (embedded sample course, inline DB DSN):

```sh
helm install codecamp ./deploy/helm \
  --set adminEmails=you@example.com \
  --set database.url='postgres://user:pass@postgres:5432/codecamp?sslmode=disable'
```

Recommended for real deployments — keep the DSN in a Secret you manage:

```sh
kubectl create secret generic codecamp-db --from-literal=DATABASE_URL='postgres://...'

helm install codecamp ./deploy/helm \
  --set adminEmails=you@example.com \
  --set database.existingSecret=codecamp-db
```

A pre-install/pre-upgrade Job migrates and seeds before the pods roll, so
replicas never race to migrate on boot (`migrations.hookJob`, default `true`).

## Ingress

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

## Bring your own course

Run the public image with your own (private) curriculum — no custom image build.
Point the chart at a git repo containing a `catalog.json`; an initContainer clones
it and the seeder reads from it via `SEED_SOURCE_DIR`:

```sh
helm install codecamp ./deploy/helm \
  --set adminEmails=you@example.com \
  --set database.existingSecret=codecamp-db \
  --set course.gitRepo=https://github.com/yourorg/your-course \
  --set course.gitRef=main \
  --set course.subPath=          # subdir holding catalog.json, if not the repo root
```

This is the intended production pattern: track the public `ghcr.io` image for the
engine and keep your curriculum in a separate (private) repo, injected at deploy
time. For a private course repo, supply credentials to the clone via a custom
`course.gitImage` / mounted token, or pre-populate the volume yourself.

## OIDC / single sign-on

```sh
helm install codecamp ./deploy/helm \
  --set adminEmails=you@example.com \
  --set database.existingSecret=codecamp-db \
  --set oidc.enabled=true \
  --set oidc.providerName='Acme SSO' \
  --set oidc.clientId=abc123 \
  --set oidc.existingSecret=codecamp-oidc \   # holds OIDC_CLIENT_SECRET
  --set oidc.discoveryUrl=https://id.example.com/.well-known/openid-configuration \
  --set oidc.redirectUri=https://codecamp.example.com/auth/callback
```

See the project README for the full OIDC env reference. Render before applying
with `helm template ... | less` to review the generated manifests.
