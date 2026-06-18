// Share helpers: QR generation and a printable take-home card. qrcode is
// imported on demand (like JSZip in download.ts) so it stays out of the initial
// bundle — nothing here runs until a camper opens the share dialog.

/** Render `text` as a crisp, scalable QR code SVG string (good for both the
 * on-screen dialog and the print page). */
export async function buildQrSvg(text: string): Promise<string> {
  const QRCode = (await import('qrcode')).default
  return QRCode.toString(text, {
    type: 'svg',
    margin: 1,
    errorCorrectionLevel: 'M',
  })
}

type ShareCard = {
  url: string
  username: string
  email: string
  /** Pre-rendered QR SVG (from buildQrSvg) so the print window needs no async. */
  qrSvg: string
}

/**
 * Open a one-page, take-home printout: Code Camp logo, the project's QR code,
 * and the camper's name + email. Rendered in a fresh window with its own light
 * stylesheet (the editor is dark) and auto-triggers the print dialog.
 */
export function printShareCard({ url, username, email, qrSvg }: ShareCard) {
  const logo = `${window.location.origin}/code-camp-logo.svg`
  const w = window.open('', '_blank', 'width=820,height=1060')
  if (!w) return // popup blocked — caller keeps the on-screen QR as fallback

  const esc = (s: string) =>
    s.replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[c]!)

  w.document.write(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8" />
<title>My Code Camp Project</title>
<style>
  @page { size: letter; margin: 0; }
  * { box-sizing: border-box; }
  html, body { height: 100%; margin: 0; }
  body {
    font-family: ui-sans-serif, system-ui, -apple-system, Segoe UI, Roboto, sans-serif;
    color: #1f4063;
    display: flex; align-items: center; justify-content: center;
    -webkit-print-color-adjust: exact; print-color-adjust: exact;
  }
  .card {
    width: 5.5in; padding: 0.6in 0.5in; text-align: center;
    display: flex; flex-direction: column; align-items: center; gap: 28px;
  }
  .logo { width: 260px; height: auto; }
  .qr { width: 320px; height: 320px; }
  .qr svg { width: 100%; height: 100%; }
  .label { font-size: 13px; letter-spacing: .08em; text-transform: uppercase; opacity: .55; }
  .name { font-size: 26px; font-weight: 700; margin: 0; }
  .email { font-size: 16px; opacity: .75; margin: 0; word-break: break-all; }
  .tagline { font-size: 14px; opacity: .6; margin: 0; }
  .url { font-size: 12px; opacity: .5; font-family: ui-monospace, monospace; word-break: break-all; }
</style>
</head>
<body>
  <div class="card">
    <img class="logo" src="${esc(logo)}" alt="Code Camp" />
    <div class="qr">${qrSvg}</div>
    <div>
      <p class="label">Scan to see my project</p>
      <p class="name">${esc(username)}</p>
      <p class="email">${esc(email)}</p>
    </div>
    <p class="tagline">Made at Code Camp 2026</p>
    <p class="url">${esc(url)}</p>
  </div>
  <script>window.onload = function () { setTimeout(function () { window.focus(); window.print(); }, 250); };</script>
</body>
</html>`)
  w.document.close()
}
