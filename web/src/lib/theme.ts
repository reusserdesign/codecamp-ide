import { useEffect, useState } from 'react'

// Light/dark theme, persisted per-browser. The ramp itself lives in CSS
// variables (index.css + tailwind.config.js); toggling just adds/removes the
// `light` class on <html>.
export type Theme = 'light' | 'dark'

const KEY = 'cc.theme'

export function getTheme(): Theme {
  return localStorage.getItem(KEY) === 'light' ? 'light' : 'dark'
}

export function applyTheme(t: Theme) {
  document.documentElement.classList.toggle('light', t === 'light')
  localStorage.setItem(KEY, t)
  window.dispatchEvent(new Event('cc:theme'))
}

/** Call once at boot (before render) so the stored theme is on <html> with no
 * flash of the wrong theme. */
export function initTheme() {
  document.documentElement.classList.toggle('light', getTheme() === 'light')
}

/** Subscribe to the current theme and get a toggle. Multiple components stay in
 * sync via the `cc:theme` event. */
export function useTheme(): [Theme, () => void] {
  const [theme, setTheme] = useState<Theme>(getTheme)
  useEffect(() => {
    const onChange = () => setTheme(getTheme())
    window.addEventListener('cc:theme', onChange)
    return () => window.removeEventListener('cc:theme', onChange)
  }, [])
  return [theme, () => applyTheme(theme === 'light' ? 'dark' : 'light')]
}
