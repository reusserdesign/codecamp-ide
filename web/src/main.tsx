import React from 'react'
import ReactDOM from 'react-dom/client'
import App from './App'
import { ErrorBoundary } from './components/ErrorBoundary'
import { ShareView } from './components/ShareView'
import { ShowcaseView } from './components/ShowcaseView'
import { UpdateBanner } from './components/UpdateBanner'
import { initTheme } from './lib/theme'
import './index.css'

initTheme()

// Build marker — bump to force a new bundle hash so index.html (served
// no-cache) points at a fresh asset URL, escaping any stale edge-cache entry.
const BUILD = '2026-06-15.pause-showcase'
console.info(`Code Camp IDE — build ${BUILD}`)

// Minimal path routing: /s/{id} is the public share viewer, /showcase is the
// public featured-work gallery, everything else is the app. Done here so the
// app's hooks aren't gated behind a conditional.
const path = window.location.pathname
const share = path.match(/^\/s\/([A-Za-z0-9]+)$/)
const showcase = path === '/showcase'

ReactDOM.createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <ErrorBoundary>
      {share ? (
        <ShareView id={share[1]} />
      ) : showcase ? (
        <ShowcaseView />
      ) : (
        <App />
      )}
      <UpdateBanner />
    </ErrorBoundary>
  </React.StrictMode>,
)
