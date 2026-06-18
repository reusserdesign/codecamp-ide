import { useEffect, useState } from 'react'

export function buildPreviewDoc(
  html: string,
  css: string,
  js: string,
  assetBase: string,
  options: { forwardConsole?: boolean } = {},
): string {
  // assetBase from the API is an absolute path like /api/assets/<mod>/<dir>/.
  // Older saved pens may still carry a relative path — prefix those.
  const baseHref = assetBase.startsWith('/')
    ? window.location.origin + assetBase
    : assetBase
      ? window.location.origin + '/api/assets/' + assetBase
      : ''
  const baseTag = baseHref ? `<base href="${baseHref}">` : ''
  const consoleForwarder = options.forwardConsole ? CONSOLE_FORWARDER : ''

  // CSS/JS only apply if the HTML actually links them — campers must wire up
  // their own <link>/<script>, like a real project. We strip the literal tags
  // (they'd 404 against the asset base) and inject the real content in their
  // place when present.
  // Use replace-and-compare (not .test) — a global regex's lastIndex is stateful
  // across .test() calls and would mis-gate on reuse.
  const afterStyles = html.replace(STYLES_LINK_RE, '')
  const bodyHtml = afterStyles.replace(SCRIPT_SRC_RE, '')
  const linksStyles = afterStyles !== html
  const linksScript = bodyHtml !== afterStyles
  const styleTag = linksStyles ? `<style>${css}</style>` : ''
  const scriptTag = linksScript
    ? `<script>
      try { ${js} } catch (e) {
        var __ccErr = document.createElement('pre');
        __ccErr.style.cssText = 'color:red;font:12px ui-monospace,monospace;white-space:pre-wrap;';
        __ccErr.textContent = String(e);
        document.body.appendChild(__ccErr);
      }
    <\/script>`
    : ''

  return `<!doctype html>
<html>
  <head>
    <meta charset="utf-8">
    ${baseTag}
    ${styleTag}
  </head>
  <body>
    ${bodyHtml}
    <script>${consoleForwarder}</script>
    ${scriptTag}
  </body>
</html>`
}

// Match the camper's link to styles.css / script src to script.js (with an
// optional ./ or / prefix). Their presence gates CSS/JS injection.
// The stylesheet link must carry rel="stylesheet" (any attribute order) — like a
// real browser, a <link> without it doesn't apply styles, so it shouldn't inject.
const STYLES_LINK_RE =
  /<link\b(?=[^>]*\brel\s*=\s*["']?stylesheet)(?=[^>]*\bhref\s*=\s*["']?(?:\.?\/)?styles\.css["'])[^>]*>/gi
const SCRIPT_SRC_RE = /<script\b[^>]*src\s*=\s*["']?(?:\.?\/)?script\.js["'][^>]*>\s*<\/script>/gi

// Injected before user JS. Mirrors console.* calls and uncaught errors back to
// the parent window via postMessage. Tagged with __ccConsole so the parent can
// distinguish these from unrelated messages.
const CONSOLE_FORWARDER = `
(function () {
  var send = function (level, args) {
    try {
      var parts = [].slice.call(args).map(function (a) {
        if (a instanceof Error) return a.stack || (a.name + ': ' + a.message);
        if (typeof a === 'string') return a;
        try { return JSON.stringify(a); } catch (e) { return String(a); }
      });
      parent.postMessage({ __ccConsole: true, level: level, message: parts.join(' ') }, '*');
    } catch (e) {}
  };
  ['log','info','warn','error','debug'].forEach(function (level) {
    var orig = console[level] && console[level].bind(console);
    console[level] = function () {
      if (orig) orig.apply(null, arguments);
      send(level, arguments);
    };
  });
  window.addEventListener('error', function (e) {
    var loc = e.filename ? ' (' + e.filename.split('/').pop() + ':' + e.lineno + ')' : '';
    send('error', [(e.message || 'Error') + loc]);
  });
  window.addEventListener('unhandledrejection', function (e) {
    send('error', ['Unhandled promise rejection: ' + String(e.reason)]);
  });
})();
`

export function Preview({
  html,
  css,
  js,
  assetBase,
  refreshKey = 0,
}: {
  html: string
  css: string
  js: string
  assetBase: string
  refreshKey?: number
}) {
  const [srcDoc, setSrcDoc] = useState('')

  // Render on demand only: the preview rebuilds when refreshKey changes (the
  // "Run" button / lesson load), NOT on every keystroke. Reads the latest
  // html/css/js at that moment, so deps intentionally omit them.
  useEffect(() => {
    setSrcDoc(buildPreviewDoc(html, css, js, assetBase, { forwardConsole: true }))
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [refreshKey])

  return (
    <iframe
      title="preview"
      srcDoc={srcDoc}
      // allow-modals lets alert()/confirm()/prompt() work; deliberately NOT
      // allow-same-origin, so the iframe still can't reach parent cookies/storage.
      sandbox="allow-scripts allow-modals"
      className="w-full h-full bg-white"
    />
  )
}
