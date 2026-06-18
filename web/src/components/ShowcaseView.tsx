import { useEffect, useState } from 'react'
import { buildPreviewDoc } from './Preview'

type ShowcasePen = {
  id: string
  title: string
  html: string
  css: string
  js: string
  assetBase: string
}

/**
 * Public, login-free gallery of instructor-featured camper work (route
 * /showcase). Each project runs in its own sandboxed iframe — exactly like the
 * editor preview and share view — so showcased code can't touch this origin.
 * No camper names or emails are exposed by the endpoint.
 */
export function ShowcaseView() {
  const [pens, setPens] = useState<ShowcasePen[] | null>(null)
  const [err, setErr] = useState(false)

  useEffect(() => {
    fetch('/api/showcase')
      .then((r) => (r.ok ? r.json() : Promise.reject(new Error(String(r.status)))))
      .then(setPens)
      .catch(() => setErr(true))
  }, [])

  return (
    <div className="min-h-screen bg-neutral-950 text-neutral-100">
      <header className="px-6 py-5 border-b border-neutral-800">
        <h1 className="text-xl font-semibold">Code Camp — Showcase</h1>
        <p className="text-sm text-neutral-400">
          A few of our campers&apos; projects. Built from scratch with HTML, CSS
          &amp; JavaScript.
        </p>
      </header>

      {err && (
        <p className="px-6 py-8 text-sm text-red-400">
          Couldn&apos;t load the showcase right now.
        </p>
      )}

      {pens && pens.length === 0 && (
        <p className="px-6 py-8 text-sm text-neutral-500">
          No featured projects yet — check back soon!
        </p>
      )}

      <div className="grid gap-5 p-6 sm:grid-cols-2 lg:grid-cols-3">
        {pens?.map((p) => (
          <figure
            key={p.id}
            className="flex flex-col border border-neutral-800 rounded-lg overflow-hidden bg-neutral-900"
          >
            <div className="h-56 bg-white">
              <iframe
                title={p.title || 'project'}
                srcDoc={buildPreviewDoc(p.html, p.css, p.js, p.assetBase)}
                // Same lockdown as the editor preview: scripts run, but no
                // allow-same-origin, so showcased code can't reach this origin's
                // storage/cookies. No allow-modals — a gallery shouldn't pop
                // alert()/prompt() at visitors.
                sandbox="allow-scripts"
                className="w-full h-full"
              />
            </div>
            <figcaption className="px-3 py-2 text-sm text-neutral-300 border-t border-neutral-800">
              {p.title || 'Untitled'}
            </figcaption>
          </figure>
        ))}
      </div>
    </div>
  )
}
