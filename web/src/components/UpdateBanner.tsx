import { useState } from 'react'
import { useVersionCheck } from '../lib/useVersionCheck'

/**
 * Non-blocking "a new version is available" prompt. Appears when the server is
 * running a newer build than this tab loaded with, and lets the user reload on
 * their own terms — never auto-reloads, because campers have unsaved work in the
 * editor and a forced reload mid-keystroke would lose it.
 *
 * Reload pulls the fresh shell (served no-store), which points at the new asset
 * hashes, so it reliably lands on the new build. Dismiss hides it for this tab;
 * it won't nag again unless a still-newer build ships.
 */
export function UpdateBanner() {
  const updateAvailable = useVersionCheck()
  const [dismissed, setDismissed] = useState(false)

  if (!updateAvailable || dismissed) return null

  return (
    <div className="fixed bottom-4 left-1/2 -translate-x-1/2 z-50 flex items-center gap-3 rounded-lg border border-neutral-700 bg-neutral-900 px-4 py-2.5 text-sm text-neutral-200 shadow-lg">
      <span>A new version of Code Camp is available.</span>
      <button
        onClick={() => window.location.reload()}
        className="rounded bg-emerald-600 px-3 py-1 text-xs font-medium text-white hover:bg-emerald-500"
      >
        Reload
      </button>
      <button
        onClick={() => setDismissed(true)}
        className="rounded px-2 py-1 text-xs text-neutral-400 hover:text-neutral-200"
      >
        Dismiss
      </button>
    </div>
  )
}
