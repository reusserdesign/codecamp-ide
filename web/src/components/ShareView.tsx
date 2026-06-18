import { useEffect, useState } from 'react'
import { buildPreviewDoc } from './Preview'

type Shared = {
  title: string
  html: string
  css: string
  js: string
  assetBase: string
}

/**
 * Public, login-free view of a shared pen (route /s/{id}). The project runs in a
 * sandboxed iframe (allow-scripts, no allow-same-origin) — exactly like the
 * editor preview — so shared code can't touch this origin's storage.
 */
export function ShareView({ id }: { id: string }) {
  const [pen, setPen] = useState<Shared | null>(null)
  const [err, setErr] = useState(false)

  useEffect(() => {
    fetch(`/api/share/${id}`)
      .then((r) => (r.ok ? r.json() : Promise.reject(new Error(String(r.status)))))
      .then(setPen)
      .catch(() => setErr(true))
  }, [id])

  if (err) {
    return (
      <div className="h-full grid place-items-center bg-neutral-950 text-neutral-300">
        <p className="text-sm">This project link is invalid or no longer available.</p>
      </div>
    )
  }
  if (!pen) {
    return (
      <div className="h-full grid place-items-center bg-neutral-950 text-neutral-500">
        <p className="text-sm">Loading…</p>
      </div>
    )
  }

  return (
    <iframe
      title={pen.title || 'Shared project'}
      srcDoc={buildPreviewDoc(pen.html, pen.css, pen.js, pen.assetBase)}
      // No allow-modals here: a shared pen is *someone else's* code shown to a
      // viewer on our origin, so alert/confirm/prompt could be used to phish
      // ("codecamp.example.com says: enter your password"). Modals only run in
      // the authoring Preview, where the code is the current user's own.
      sandbox="allow-scripts"
      className="w-full h-full border-0 bg-white"
    />
  )
}
