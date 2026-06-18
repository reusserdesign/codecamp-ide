import { useEffect, useState } from 'react'
import { buildQrSvg, printShareCard } from '../lib/shareCard'

/**
 * Share dialog: the Code Camp logo, the project's public URL with a copy
 * button, a QR code anyone can scan, and a Print button that produces a
 * one-page take-home card (see printShareCard). Light-themed to suit the logo
 * and to read like the thing it can become on paper.
 */
export function ShareModal({
  url,
  user,
  onClose,
}: {
  url: string
  user: { username: string; email: string }
  onClose: () => void
}) {
  const [qrSvg, setQrSvg] = useState<string>('')
  const [copied, setCopied] = useState(false)

  // Generate the QR once for this URL; reused for both the dialog and printout.
  useEffect(() => {
    let alive = true
    void buildQrSvg(url).then((svg) => {
      if (alive) setQrSvg(svg)
    })
    return () => {
      alive = false
    }
  }, [url])

  // Close on Escape, like a standard dialog.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [onClose])

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(url)
      setCopied(true)
      setTimeout(() => setCopied(false), 1500)
    } catch {
      /* clipboard blocked — the URL is still visible to copy by hand */
    }
  }

  return (
    <div
      className="fixed inset-0 z-50 grid place-items-center bg-black/60 p-4"
      role="dialog"
      aria-modal="true"
      aria-label="Share your project"
      onClick={onClose}
    >
      <div
        className="w-[24rem] max-w-full flex flex-col items-center gap-5 rounded-xl bg-white p-6 text-[#1f4063] shadow-2xl"
        onClick={(e) => e.stopPropagation()}
      >
        <img src="/code-camp-logo.svg" alt="Code Camp" className="w-44 h-auto" />

        <div className="w-full flex flex-col gap-1.5">
          <label className="text-xs font-medium opacity-70">Share this link</label>
          <div className="flex items-stretch gap-2">
            <input
              readOnly
              value={url}
              onFocus={(e) => e.currentTarget.select()}
              className="flex-1 min-w-0 rounded border border-[#1f4063]/30 bg-[#1f4063]/5 px-3 py-2 text-sm font-mono outline-none focus:border-[#1f4063]"
            />
            <button
              onClick={copy}
              className="shrink-0 rounded bg-[#1f4063] px-3 py-2 text-sm font-medium text-white hover:bg-[#1f4063]/90"
            >
              {copied ? 'Copied ✓' : 'Copy'}
            </button>
          </div>
        </div>

        <div
          className="w-52 h-52 [&>svg]:w-full [&>svg]:h-full"
          aria-label="QR code linking to your project"
          dangerouslySetInnerHTML={{ __html: qrSvg }}
        />

        <div className="flex w-full items-center gap-2">
          <button
            onClick={() => printShareCard({ url, username: user.username, email: user.email, qrSvg })}
            disabled={!qrSvg}
            className="flex-1 rounded border border-[#1f4063]/30 px-3 py-2 text-sm font-medium hover:bg-[#1f4063]/5 disabled:opacity-40"
          >
            🖨 Print card
          </button>
          <button
            onClick={onClose}
            className="flex-1 rounded px-3 py-2 text-sm text-[#1f4063]/70 hover:text-[#1f4063]"
          >
            Close
          </button>
        </div>
      </div>
    </div>
  )
}
