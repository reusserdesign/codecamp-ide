import { useEffect, useState } from 'react'

/**
 * Polls /api/version and reports when the server is running a newer build than
 * the one this tab loaded with. The server fingerprints each deploy from the
 * built index.html (see api buildVersion), so any deploy that changes an asset
 * flips this value.
 *
 * We capture the *first* response as this tab's baseline rather than baking a
 * build constant into the bundle — that way the baseline is always whatever the
 * shell actually served, and there's nothing to remember to bump.
 *
 * Returns true once a newer build is seen; never flips back (the only cure is a
 * reload). Checks on an interval and whenever the tab regains focus / the
 * network returns, so a tab left open overnight notices promptly when reopened.
 */
export function useVersionCheck(intervalMs = 60_000): boolean {
  const [updateAvailable, setUpdateAvailable] = useState(false)

  useEffect(() => {
    let baseline: string | null = null
    let stopped = false

    async function check() {
      if (stopped || document.visibilityState === 'hidden') return
      try {
        const res = await fetch('/api/version', { cache: 'no-store' })
        if (!res.ok) return
        const { build } = (await res.json()) as { build: string }
        if (!build || build === 'dev') return // dev server has no real build
        if (baseline === null) {
          baseline = build
        } else if (build !== baseline) {
          setUpdateAvailable(true)
        }
      } catch {
        // Offline or a transient blip — just try again next tick.
      }
    }

    const id = window.setInterval(check, intervalMs)
    const onFocus = () => {
      if (document.visibilityState === 'visible') check()
    }
    document.addEventListener('visibilitychange', onFocus)
    window.addEventListener('online', onFocus)
    check()

    return () => {
      stopped = true
      window.clearInterval(id)
      document.removeEventListener('visibilitychange', onFocus)
      window.removeEventListener('online', onFocus)
    }
  }, [intervalMs])

  return updateAvailable
}
