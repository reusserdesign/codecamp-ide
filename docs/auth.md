# Authentication

## Email + password

Email-first flow: `/api/auth/check` branches the client to password login,
first-time password setup (for legacy email-only accounts), or registration.
Passwords are bcrypt-hashed; sessions are DB-backed bearer tokens.

Forgot a password? An instructor clears it from **Admin → Campers** ("reset
password") — the account becomes passwordless and the camper picks a new one on
next sign-in. Out of band, the CLI works too:

```sh
go run ./cmd/api set-password <email> <password>
```

## Single sign-on (optional)

When `OIDC_CLIENT_ID` is set, the sign-in screen also offers a
**"Sign in with `OIDC_PROVIDER_NAME`"** button. The Authorization Code flow runs
server-side (`/api/oidc/login` → provider → `/auth/callback`), the id_token is
verified, and the same DB session is issued; the token returns to the SPA in the
URL fragment.

- SSO accounts whose email is in `ADMIN_EMAILS` become instructors.
- Campers without an SSO account keep using email + password.
- See [Configuration → OIDC](configuration.md#oidc-single-sign-on-optional) for
  all the env vars.

## Roles & the admin panel

Instructors (`role='instructor'`, granted via `ADMIN_EMAILS`) get the admin panel
at `?admin=1`:

- **Lessons** — lock/unlock per-lesson or per-day. Locked lessons are disabled in
  the camper picker and 403 on open; saved camper work is never deleted by
  locking.
- **Campers** — roster of every camper and their saved work. Open a project to
  run it live and remotely fix it (the fix overwrites that camper's copy).

Admin routes live under `/api/admin/*` behind an instructor check. Campers use
`(user, lesson)`-scoped routes under `/api/users/{id}/pens/{lesson}`.
