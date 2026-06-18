import { useEffect, useRef, useState } from 'react'
import { AdminPanel } from './components/AdminPanel'
import { Console, type ConsoleEntry } from './components/Console'
import { Editor } from './components/Editor'
import { FileTree, AssetPreview } from './components/FileTree'
import { Preview, buildPreviewDoc } from './components/Preview'
import { ShareModal } from './components/ShareModal'
import { SignIn } from './components/SignIn'
import { SnippetsPanel } from './components/SnippetsPanel'
import { Split } from './components/Split'
import { useTheme } from './lib/theme'
import {
  clearToken,
  getLesson,
  getToken,
  getUserLessonPen,
  listLessonAssets,
  listLessons,
  LockedError,
  logout,
  me,
  saveUserLessonPen,
  setToken,
  type AssetEntry,
  type LessonSummary,
  type User,
} from './lib/api'

type Tab = 'html' | 'css' | 'js'
type SaveState = 'idle' | 'saving' | 'saved' | 'error'

const EMAIL_KEY = 'cc.email'
const USER_KEY = 'cc.user'
const FORMAT_ON_SAVE_KEY = 'cc.formatOnSave'

export default function App() {
  const [theme, toggleTheme] = useTheme()
  const [user, setUser] = useState<User | null>(() => loadStoredUser())
  const [tab, setTab] = useState<Tab>('html')
  const [title, setTitle] = useState('Untitled')
  const [code, setCode] = useState({ html: '', css: '', js: '' })
  const [assetBase, setAssetBase] = useState('')
  const [save, setSave] = useState<SaveState>('idle')
  const [dirty, setDirty] = useState(false)
  const [lessons, setLessons] = useState<LessonSummary[]>([])
  const [currentLesson, setCurrentLesson] = useState<string>('')
  const [assets, setAssets] = useState<AssetEntry[]>([])
  const [selectedAsset, setSelectedAsset] = useState<AssetEntry | null>(null)
  const [formatting, setFormatting] = useState(false)
  const [penId, setPenId] = useState<string | null>(null)
  const [shareUrl, setShareUrl] = useState<string | null>(null)
  const [formatOnSave, setFormatOnSave] = useState(
    () => localStorage.getItem(FORMAT_ON_SAVE_KEY) !== 'false', // default on
  )
  const [consoleEntries, setConsoleEntries] = useState<ConsoleEntry[]>([])
  const [refreshKey, setRefreshKey] = useState(0)
  const [previewStale, setPreviewStale] = useState(false)
  const [adminOpen, setAdminOpen] = useState(
    () => new URLSearchParams(window.location.search).get('admin') === '1',
  )
  const [lockedNotice, setLockedNotice] = useState(false)
  const [online, setOnline] = useState(true)
  const consoleIdRef = useRef(0)
  const saveNowRef = useRef<() => void>(() => {})
  const runRef = useRef<() => void>(() => {})

  // OIDC callback redirects to /#token=<session>. Pick it up, store it, fetch
  // the user, and scrub the fragment from the URL.
  useEffect(() => {
    if (!window.location.hash) return
    const frag = new URLSearchParams(window.location.hash.slice(1))
    const token = frag.get('token')
    const url = window.location.pathname + window.location.search
    if (token) {
      setToken(token)
      window.history.replaceState({}, '', url)
      me()
        .then((u) => storeUser(u, setUser))
        .catch(() => {})
    } else if (frag.get('oidc_error')) {
      console.error('OIDC sign-in failed:', frag.get('oidc_error'))
      window.history.replaceState({}, '', url)
    }
  }, [])

  // Any API call hitting a dead/expired session bounces back to sign-in.
  useEffect(() => {
    const onUnauthorized = () => {
      localStorage.removeItem(USER_KEY)
      setUser(null)
    }
    window.addEventListener('cc:unauthorized', onUnauthorized)
    return () => window.removeEventListener('cc:unauthorized', onUnauthorized)
  }, [])

  // Connection awareness: a DNS/VPN drop makes API calls fail silently and the
  // editor look "broken" (blank preview). Surface it as a banner instead, and
  // refetch the catalog once we're back so it heals without a manual reload.
  // cc:online fires on *every* successful request, so a ref gates the recovery
  // work to the actual offline→online transition (else listLessons would loop).
  const onlineRef = useRef(true)
  useEffect(() => {
    const goOffline = () => {
      onlineRef.current = false
      setOnline(false)
    }
    const goOnline = () => {
      if (onlineRef.current) return // already online — ignore the steady stream
      onlineRef.current = true
      setOnline(true)
      // Re-pull lessons on recovery; current editor content is left untouched.
      listLessons()
        .then(setLessons)
        .catch(() => {})
    }
    window.addEventListener('cc:offline', goOffline)
    window.addEventListener('cc:online', goOnline)
    window.addEventListener('offline', goOffline)
    window.addEventListener('online', goOnline)
    return () => {
      window.removeEventListener('cc:offline', goOffline)
      window.removeEventListener('cc:online', goOnline)
      window.removeEventListener('offline', goOffline)
      window.removeEventListener('online', goOnline)
    }
  }, [])

  // Validate the stored session on boot and refresh the user (role may have
  // changed). A failed check is handled by the cc:unauthorized listener.
  useEffect(() => {
    if (!user || !getToken()) {
      if (user && !getToken()) setUser(null)
      return
    }
    me()
      .then((u) => storeUser(u, setUser))
      .catch(() => {})
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  // Poll the lesson list so instructor lock changes reach campers without a
  // reload. The picker disables locked lessons; current work is untouched.
  useEffect(() => {
    if (!user) return
    const tick = async () => {
      if (document.visibilityState !== 'visible') return
      const ls = await listLessons().catch(() => null)
      if (ls) setLessons(ls)
    }
    const t = setInterval(tick, 15_000)
    return () => clearInterval(t)
  }, [user?.id])

  // Surface a gentle banner when the open lesson gets locked mid-session.
  useEffect(() => {
    if (!currentLesson) return
    const l = lessons.find((x) => x.slug === currentLesson)
    setLockedNotice(Boolean(l?.locked) && user?.role !== 'instructor')
  }, [lessons, currentLesson, user?.role])

  // Subscribe once to console messages from the preview iframe.
  useEffect(() => {
    const onMessage = (e: MessageEvent) => {
      const d = e.data
      if (!d || typeof d !== 'object' || !d.__ccConsole) return
      const entry: ConsoleEntry = {
        id: ++consoleIdRef.current,
        level: d.level,
        message: String(d.message ?? ''),
      }
      // Cap buffer so a runaway log loop can't blow up memory.
      setConsoleEntries((prev) => {
        const next = [...prev, entry]
        return next.length > 500 ? next.slice(next.length - 500) : next
      })
    }
    window.addEventListener('message', onMessage)
    return () => window.removeEventListener('message', onMessage)
  }, [])

  // Once we know the user, load the catalog and seed the editor from the
  // lesson chosen via ?lesson= (or the first one). If the user already has a
  // saved pen for that lesson, prefer their saved copy.
  useEffect(() => {
    if (!user) return
    const params = new URLSearchParams(window.location.search)
    const requested = params.get('lesson')

    const init = async () => {
      const ls = await listLessons().catch(() => [] as LessonSummary[])
      setLessons(ls)
      const unlocked = (l: LessonSummary) =>
        !l.locked || user.role === 'instructor'
      const slug =
        requested && ls.some((l) => l.slug === requested && unlocked(l))
          ? requested
          : ls.find(unlocked)?.slug
      if (slug) await loadLesson(slug, user)
    }

    init().catch((e) => {
      console.error(e)
      setSave('error')
    })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [user?.id])

  // Debounced autosave per (user, lesson). Runs only after a user edit marks
  // the buffer dirty — never on initial seed or lesson switch.
  useEffect(() => {
    if (!dirty || !user || !currentLesson) return
    setSave('saving')
    const t = setTimeout(async () => {
      try {
        const saved = await saveUserLessonPen(user.id, currentLesson, {
          title,
          html: code.html,
          css: code.css,
          js: code.js,
          assetBase,
        })
        setPenId(saved.id)
        setSave('saved')
      } catch (e) {
        console.error(e)
        setSave('error')
      }
    }, 800)
    return () => clearTimeout(t)
  }, [title, code, assetBase, dirty, user, currentLesson])

  const loadLesson = async (slug: string, u: User) => {
    const saved = await getUserLessonPen(u.id, slug).catch(() => null)
    setPenId(saved?.id ?? null)
    setShareUrl(null)
    if (saved) {
      setTitle(saved.title || 'Untitled')
      setCode({ html: saved.html, css: saved.css, js: saved.js })
      setAssetBase(saved.assetBase || '')
    } else {
      let lesson
      try {
        lesson = await getLesson(slug)
      } catch (e) {
        if (e instanceof LockedError) {
          setLockedNotice(true)
          return
        }
        throw e
      }
      setTitle(lesson.title)
      setCode({ html: lesson.html, css: lesson.css, js: lesson.js })
      setAssetBase(lesson.assetBase || '')
    }
    setCurrentLesson(slug)
    setDirty(false)
    setSave('idle')
    setConsoleEntries([])
    setSelectedAsset(null)
    setPreviewStale(false)
    setRefreshKey((n) => n + 1) // render the loaded lesson immediately
    setAssets(await listLessonAssets(slug).catch(() => [] as AssetEntry[]))
    const url = new URL(window.location.href)
    url.searchParams.set('lesson', slug)
    window.history.replaceState({}, '', url)
  }

  const markDirty = () => setDirty(true)
  const setLang = (lang: Tab) => (value: string) => {
    markDirty()
    setPreviewStale(true) // edits don't auto-render; preview is now behind
    setCode((c) => ({ ...c, [lang]: value }))
  }
  const selectFile = (lang: Tab) => {
    setSelectedAsset(null)
    setTab(lang)
  }

  // Pretty-print the open file with Prettier (loaded on demand). A syntax error
  // throws — we just leave the code as-is so a mid-typo kid isn't disrupted.
  const formatCurrent = async () => {
    if (selectedAsset) return
    setFormatting(true)
    try {
      const { formatCode } = await import('./lib/format')
      const out = await formatCode(tab, code[tab])
      if (out !== code[tab]) {
        markDirty()
        setCode((c) => ({ ...c, [tab]: out }))
      }
    } catch (e) {
      console.error('format failed (likely a syntax error):', e)
    } finally {
      setFormatting(false)
    }
  }

  const toggleFormatOnSave = () => {
    setFormatOnSave((on) => {
      const next = !on
      localStorage.setItem(FORMAT_ON_SAVE_KEY, String(next))
      return next
    })
  }

  // Explicit save (Cmd/Ctrl+S): optionally format the open file, then persist
  // right away. Separate from the debounced autosave so formatting never fires
  // mid-typing. Saves with the formatted text directly (state updates are async).
  const saveNow = async () => {
    if (!user || !currentLesson) return
    let next = code
    if (formatOnSave && !selectedAsset) {
      try {
        const { formatCode } = await import('./lib/format')
        const out = await formatCode(tab, code[tab])
        if (out !== code[tab]) {
          next = { ...code, [tab]: out }
          setCode(next)
        }
      } catch (e) {
        console.error('format on save failed (likely a syntax error):', e)
      }
    }
    setSave('saving')
    try {
      const saved = await saveUserLessonPen(user.id, currentLesson, {
        title,
        html: next.html,
        css: next.css,
        js: next.js,
        assetBase,
      })
      setPenId(saved.id)
      setDirty(false)
      setSave('saved')
    } catch (e) {
      console.error(e)
      setSave('error')
    }
  }

  // Keep the ref pointed at the latest saveNow so the key listener (registered
  // once) always runs with current state.
  useEffect(() => {
    saveNowRef.current = saveNow
    runRef.current = run
  })

  // Download the project as a zip (index.html + styles.css + script.js + assets/).
  const download = async () => {
    const { downloadZip } = await import('./lib/download')
    await downloadZip(title, code.html, code.css, code.js, assets)
  }

  // Ensure the project is saved, then produce a public share link and copy it.
  const share = async () => {
    if (!user || !currentLesson) return
    let id = penId
    if (!id || dirty) {
      try {
        const saved = await saveUserLessonPen(user.id, currentLesson, {
          title,
          html: code.html,
          css: code.css,
          js: code.js,
          assetBase,
        })
        id = saved.id
        setPenId(id)
        setDirty(false)
        setSave('saved')
      } catch (e) {
        console.error(e)
        setSave('error')
        return
      }
    }
    const url = `${window.location.origin}/s/${id}`
    setShareUrl(url)
    void navigator.clipboard?.writeText(url).catch(() => {})
  }

  // Cmd/Ctrl+S saves; Cmd/Ctrl+Enter runs the preview. Both registered once.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (!(e.metaKey || e.ctrlKey)) return
      if (e.key.toLowerCase() === 's') {
        e.preventDefault()
        void saveNowRef.current()
      } else if (e.key === 'Enter') {
        e.preventDefault()
        runRef.current()
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

  const switchLesson = async (slug: string) => {
    if (!slug || slug === currentLesson || !user) return
    const l = lessons.find((x) => x.slug === slug)
    if (l?.locked && user.role !== 'instructor') return
    await loadLesson(slug, user)
  }

  // Run the current code: rebuild the preview iframe and clear the console.
  // The preview no longer auto-updates on edit — this is the only thing that
  // applies your changes (or restarts a game from scratch).
  const run = () => {
    setConsoleEntries([])
    setPreviewStale(false)
    setRefreshKey((n) => n + 1)
  }

  // Open the current preview as a full-page tab. Uses a Blob URL so the
  // sibling /api/assets/... paths from <base href> still resolve, and revokes
  // it after the tab has loaded so we don't leak handles.
  const openInNewTab = () => {
    const doc = buildPreviewDoc(code.html, code.css, code.js, assetBase)
    const blob = new Blob([doc], { type: 'text/html;charset=utf-8' })
    const url = URL.createObjectURL(blob)
    const w = window.open(url, '_blank', 'noopener,noreferrer')
    if (!w) {
      URL.revokeObjectURL(url)
      alert('Pop-up blocked — allow pop-ups for this site to open in a new tab.')
      return
    }
    // Release the Blob URL once the new tab has had time to load its content.
    setTimeout(() => URL.revokeObjectURL(url), 60_000)
  }

  // Reseed the current lesson from its source, discarding the user's saved
  // copy for this lesson only.
  const resetLesson = async () => {
    if (!user || !currentLesson) return
    if (!confirm('Reset this lesson? Your saved work for this lesson will be lost.')) return
    const lesson = await getLesson(currentLesson)
    setTitle(lesson.title)
    setCode({ html: lesson.html, css: lesson.css, js: lesson.js })
    setAssetBase(lesson.assetBase || '')
    setDirty(true)
  }

  const signOut = async () => {
    await logout().catch(() => {})
    clearToken()
    localStorage.removeItem(USER_KEY)
    setUser(null)
    setLessons([])
    setCurrentLesson('')
    setCode({ html: '', css: '', js: '' })
    setTitle('Untitled')
  }

  const toggleAdmin = (open: boolean) => {
    setAdminOpen(open)
    const url = new URL(window.location.href)
    if (open) url.searchParams.set('admin', '1')
    else url.searchParams.delete('admin')
    window.history.replaceState({}, '', url)
  }

  if (!user) {
    return <SignIn onSignIn={(u) => storeUser(u, setUser)} />
  }

  if (adminOpen && user.role === 'instructor') {
    return <AdminPanel onClose={() => toggleAdmin(false)} />
  }

  return (
    <div className="h-full flex flex-col">
      <header className="px-4 py-2 border-b border-neutral-800 flex items-center gap-3">
        <span className="font-semibold">Code Camp IDE</span>
        <input
          value={title}
          onChange={(e) => {
            markDirty()
            setTitle(e.target.value)
          }}
          className="bg-transparent border-b border-transparent hover:border-neutral-700 focus:border-neutral-500 outline-none px-1 text-sm"
        />
        <SaveBadge state={save} />
        <LessonPicker
          lessons={lessons}
          value={currentLesson}
          onChange={switchLesson}
          instructor={user.role === 'instructor'}
        />
        <button
          onClick={run}
          className={`text-xs px-2 py-1 rounded border ${
            previewStale
              ? 'border-emerald-500 bg-emerald-600 text-white hover:bg-emerald-500'
              : 'border-emerald-700 text-emerald-300 hover:bg-emerald-900/30'
          }`}
          title="Run your code and update the preview (⌘/Ctrl+Enter)"
        >
          ▶ Run{previewStale ? ' •' : ''}
        </button>
        <ToolbarMenu
          showFileActions={!selectedAsset}
          formatting={formatting}
          formatOnSave={formatOnSave}
          onFormat={formatCurrent}
          onToggleFormatOnSave={toggleFormatOnSave}
          onOpenInNewTab={openInNewTab}
          onShare={share}
          onDownload={download}
          onReset={resetLesson}
        />
        <span className="ml-auto text-xs text-neutral-500 font-mono flex items-center gap-2">
          <button
            onClick={toggleTheme}
            className="text-neutral-400 hover:text-neutral-200 border border-neutral-700 px-1.5 py-1 rounded"
            title={theme === 'light' ? 'Switch to dark mode' : 'Switch to light mode'}
            aria-label="Toggle light/dark mode"
          >
            {theme === 'light' ? '🌙' : '☀️'}
          </button>
          {user.role === 'instructor' && (
            <button
              onClick={() => toggleAdmin(true)}
              className="text-amber-400 hover:text-amber-300 border border-amber-400/40 px-2 py-1 rounded"
              title="Lock and unlock lessons"
            >
              instructor
            </button>
          )}
          <span title={user.email}>{user.username || user.email}</span>
          <button
            onClick={signOut}
            className="text-neutral-500 hover:text-neutral-300 underline"
          >
            sign out
          </button>
        </span>
      </header>

      {!online && (
        <div className="px-4 py-1.5 text-xs bg-red-900/50 text-red-200 border-b border-red-800 flex items-center gap-2">
          <span>
            ⚠ Can’t reach the server — check your connection (Wi-Fi / VPN).
            Reconnecting… Your work in the editor is safe.
          </span>
          <button
            onClick={() => window.location.reload()}
            className="ml-auto underline hover:text-red-100"
          >
            retry
          </button>
        </div>
      )}

      {lockedNotice && (
        <div className="px-4 py-1.5 text-xs bg-amber-900/40 text-amber-200 border-b border-amber-800">
          🔒 This lesson was locked by your instructor. Your saved work is
          safe — pick another lesson from the dropdown.
        </div>
      )}

      {shareUrl && user && (
        <ShareModal
          url={shareUrl}
          user={{ username: user.username, email: user.email }}
          onClose={() => setShareUrl(null)}
        />
      )}

      <div className="flex-1 flex min-h-0">
        <FileTree
          activeTab={tab}
          assetSelected={selectedAsset !== null}
          selectedAssetPath={selectedAsset?.path ?? null}
          onSelectFile={selectFile}
          assets={assets}
          onSelectAsset={setSelectedAsset}
          footer={<SnippetsPanel lesson={currentLesson} />}
        />
        <Split
          left={
            selectedAsset ? (
              <AssetPreview entry={selectedAsset} />
            ) : (
              <>
                <div className="flex border-b border-neutral-800 bg-neutral-900/60">
                  <div className="px-3 py-1.5 text-xs text-neutral-300 border-r border-neutral-800 bg-neutral-900">
                    {fileNameFor(tab)}
                  </div>
                </div>
                <div className="flex-1 min-h-0">
                  <Editor lang={tab} value={code[tab]} onChange={setLang(tab)} />
                </div>
              </>
            )
          }
          right={
            <div className="flex flex-col h-full min-h-0">
              <div className="flex-1 min-h-0">
                <Preview
                  html={code.html}
                  css={code.css}
                  js={code.js}
                  assetBase={assetBase}
                  refreshKey={refreshKey}
                />
              </div>
              <div className="h-48 min-h-0">
                <Console
                  entries={consoleEntries}
                  onClear={() => setConsoleEntries([])}
                />
              </div>
            </div>
          }
        />
      </div>
    </div>
  )
}

function loadStoredUser(): User | null {
  try {
    const raw = localStorage.getItem(USER_KEY)
    if (!raw) return null
    const u = JSON.parse(raw) as User
    if (u && u.id && u.email) return u
  } catch {}
  return null
}

function storeUser(u: User, setUser: (u: User) => void) {
  localStorage.setItem(USER_KEY, JSON.stringify(u))
  localStorage.setItem(EMAIL_KEY, u.email)
  setUser(u)
}

function LessonPicker({
  lessons,
  value,
  onChange,
  instructor,
}: {
  lessons: LessonSummary[]
  value: string
  onChange: (slug: string) => void
  instructor: boolean
}) {
  if (lessons.length === 0) return null
  const groups = new Map<string, { pos: number; lessons: LessonSummary[] }>()
  for (const l of lessons) {
    const g = groups.get(l.groupLabel) ?? { pos: l.groupPos, lessons: [] }
    g.lessons.push(l)
    groups.set(l.groupLabel, g)
  }
  const ordered = [...groups.entries()].sort((a, b) => a[1].pos - b[1].pos)
  const selectable = (l: LessonSummary) => !l.locked || instructor

  // Day is derived from the open lesson's group, so the two selects stay in
  // sync. The lesson select then lists only that day's lessons.
  const currentDay = lessons.find((l) => l.slug === value)?.groupLabel ?? ordered[0][0]
  const dayLessons = groups.get(currentDay)?.lessons ?? []

  // Switching day jumps to that day's first open lesson so the editor loads.
  const pickDay = (label: string) => {
    const ls = groups.get(label)?.lessons ?? []
    const next = ls.find(selectable) ?? ls[0]
    if (next && next.slug !== value) onChange(next.slug)
  }

  const cls = 'bg-neutral-900 border border-neutral-700 text-xs px-2 py-1 rounded'
  return (
    <span className="ml-3 flex items-center gap-2">
      <select
        value={currentDay}
        onChange={(e) => pickDay(e.target.value)}
        className={cls}
        aria-label="Day"
      >
        {ordered.map(([label, g]) => (
          <option key={label} value={label} disabled={!g.lessons.some(selectable)}>
            {label}
          </option>
        ))}
      </select>
      <select
        value={value}
        onChange={(e) => onChange(e.target.value)}
        className={cls}
        aria-label="Lesson"
      >
        {!value && (
          <option value="" disabled>
            select lesson…
          </option>
        )}
        {dayLessons.map((l) => (
          <option key={l.slug} value={l.slug} disabled={l.locked && !instructor}>
            {l.locked ? `🔒 ${l.title}` : l.title}
          </option>
        ))}
      </select>
    </span>
  )
}

// Secondary toolbar actions, collapsed into one ☰ menu so the header stays
// uncluttered. The primary ▶ Run action stays out as its own button.
function ToolbarMenu({
  showFileActions,
  formatting,
  formatOnSave,
  onFormat,
  onToggleFormatOnSave,
  onOpenInNewTab,
  onShare,
  onDownload,
  onReset,
}: {
  showFileActions: boolean
  formatting: boolean
  formatOnSave: boolean
  onFormat: () => void
  onToggleFormatOnSave: () => void
  onOpenInNewTab: () => void
  onShare: () => void
  onDownload: () => void
  onReset: () => void
}) {
  const [open, setOpen] = useState(false)
  const ref = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!open) return
    const onDown = (e: MouseEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false)
    }
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setOpen(false)
    }
    document.addEventListener('mousedown', onDown)
    document.addEventListener('keydown', onKey)
    return () => {
      document.removeEventListener('mousedown', onDown)
      document.removeEventListener('keydown', onKey)
    }
  }, [open])

  const item =
    'w-full text-left text-xs px-3 py-1.5 hover:bg-neutral-800 disabled:opacity-50 disabled:hover:bg-transparent flex items-center gap-2'
  const run = (fn: () => void) => () => {
    fn()
    setOpen(false)
  }

  return (
    <div className="relative" ref={ref}>
      <button
        onClick={() => setOpen((o) => !o)}
        aria-haspopup="menu"
        aria-expanded={open}
        className="text-xs text-neutral-400 hover:text-neutral-200 border border-neutral-700 px-2 py-1 rounded"
        title="More actions"
      >
        ☰ menu
      </button>
      {open && (
        <div
          role="menu"
          className="absolute left-0 mt-1 w-44 z-20 bg-neutral-900 border border-neutral-700 rounded shadow-lg py-1"
        >
          {showFileActions && (
            <button
              role="menuitem"
              onClick={run(onFormat)}
              disabled={formatting}
              className={item}
              title="Tidy up the formatting of this file"
            >
              {formatting ? 'formatting…' : '✨ format'}
            </button>
          )}
          {showFileActions && (
            <label
              className="text-xs px-3 py-1.5 hover:bg-neutral-800 flex items-center gap-2 select-none cursor-pointer"
              title="Tidy the file automatically when you save (⌘/Ctrl+S)"
            >
              <input
                type="checkbox"
                checked={formatOnSave}
                onChange={onToggleFormatOnSave}
                className="accent-emerald-600"
              />
              format on save
            </label>
          )}
          <button
            role="menuitem"
            onClick={run(onOpenInNewTab)}
            className={item}
            title="Open your site in a new browser tab"
          >
            open ↗
          </button>
          <button
            role="menuitem"
            onClick={run(onShare)}
            className={item}
            title="Save and get a public link to your project"
          >
            🔗 share
          </button>
          <button
            role="menuitem"
            onClick={run(onDownload)}
            className={item}
            title="Download your project as a .zip"
          >
            ⤓ download
          </button>
          <button
            role="menuitem"
            onClick={run(onReset)}
            className={item}
            title="Replace your saved work for this lesson with the original starter"
          >
            reset
          </button>
        </div>
      )}
    </div>
  )
}

function fileNameFor(t: Tab): string {
  return t === 'html' ? 'index.html' : t === 'css' ? 'styles.css' : 'script.js'
}

function SaveBadge({ state }: { state: SaveState }) {
  const map: Record<SaveState, { text: string; cls: string }> = {
    idle: { text: '·', cls: 'text-neutral-600' },
    saving: { text: 'saving…', cls: 'text-amber-400' },
    saved: { text: 'saved', cls: 'text-emerald-400' },
    error: { text: 'save failed', cls: 'text-red-400' },
  }
  const s = map[state]
  return <span className={`text-xs ${s.cls}`}>{s.text}</span>
}
