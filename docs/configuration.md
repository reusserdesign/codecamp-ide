# Configuration

All configuration is via environment variables.

| Var | Purpose | Default |
|---|---|---|
| `DATABASE_URL` | Postgres DSN — **required** | — |
| `ADMIN_EMAILS` | Comma-separated instructor emails, promoted at startup | — |
| `SEED_SOURCE_DIR` | Path to a course directory (`catalog.json` at its root) to seed instead of the embedded sample course | — (embedded sample) |
| `RUN_MIGRATIONS` | Set `false` to skip migrate-on-boot (e.g. when a separate job runs them) | `true` |
| `SESSION_TTL` | Session token lifetime (Go duration) | `720h` |
| `PORT` | API listen port | `8080` |

## OIDC / single sign-on (optional)

Leave `OIDC_CLIENT_ID` unset to disable SSO and use only the built-in
email + password flow.

| Var | Purpose | Default |
|---|---|---|
| `OIDC_CLIENT_ID` | Enables single sign-on when set | — |
| `OIDC_CLIENT_SECRET` | Client secret — inject from a secret manager, never commit | — |
| `OIDC_PROVIDER_NAME` | Sign-in button label ("Sign in with …") | `SSO` |
| `OIDC_REDIRECT_URI` | Registered callback, e.g. `https://codecamp.example.com/auth/callback` | — |
| `OIDC_DISCOVERY_URL` | Provider discovery document | — |
| `OIDC_SCOPES` | Space-separated scopes | `openid profile email` |
| `OIDC_ALLOWED_HOSTS` | Extra hosts SSO should work on (per-host redirect URI) | — |
| `OIDC_ALLOW_UNVERIFIED_EMAIL` | Trust the email claim when the provider omits `email_verified` — enable only for a trusted first-party IdP | `false` |

If the provider doesn't support discovery, set the endpoints explicitly instead
of `OIDC_DISCOVERY_URL`: `OIDC_AUTHORIZE_URL`, `OIDC_TOKEN_URL`,
`OIDC_USERINFO_URL`, `OIDC_JWKS_URL`, `OIDC_END_SESSION_URL`.

!!! warning "Secrets"
    Keep `OIDC_CLIENT_SECRET` and `DATABASE_URL` out of source control. Inject
    them from your platform's secret manager (e.g. a Kubernetes `Secret`).

See [`.env.example`](https://github.com/reusserdesign/codecamp-ide/blob/main/.env.example)
for a copy-paste template.
