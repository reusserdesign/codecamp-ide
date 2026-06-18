# Security

## Reporting a vulnerability

Report security issues **privately** via GitHub's private vulnerability reporting
(the repository's **Security** tab → **Report a vulnerability**) — not as a public
issue. See [`SECURITY.md`](https://github.com/reusserdesign/codecamp-ide/blob/main/SECURITY.md)
for the full policy. This is a best-effort project: please allow a reasonable
window for a fix before public disclosure.

## The sandbox model

Campers' HTML/CSS/JS runs in the live preview and in shared/printed views. This
is intentional and sandboxed:

- Preview and share iframes run with `sandbox="allow-scripts"` and **no**
  `allow-same-origin`, so user code cannot read the parent origin's cookies or
  storage. **Do not add `allow-same-origin`.**
- The authoring **Preview** additionally gets `allow-modals` (so a camper's own
  `alert`/`confirm`/`prompt` works). **ShareView deliberately omits it**, since a
  shared pen is another user's code on your origin and modal dialogs could be
  used to phish the viewer.
- Session tokens live in the parent app's `localStorage` only; the sandboxed
  iframe cannot reach them.

Reports that demonstrate a way around these boundaries — origin/cookie/storage
access, token theft, stored XSS escaping the sandbox — are in scope and valued.

## Operator responsibilities

- Keep `OIDC_CLIENT_SECRET` and `DATABASE_URL` out of source control; inject them
  from your platform's secret manager.
- Serve over HTTPS in production.
- Set `ADMIN_EMAILS` deliberately — it grants the instructor role.
- Leave `OIDC_ALLOW_UNVERIFIED_EMAIL=false` unless your IdP is fully trusted;
  the instructor role is keyed on the email claim.
