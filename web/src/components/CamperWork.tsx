import { useEffect, useState } from 'react'
import {
  adminFeaturePen,
  adminFixCamperPen,
  adminGetCamperPen,
  adminListCampers,
  adminResetCamperPassword,
  type Camper,
  type CamperPenSummary,
} from '../lib/api'
import { Editor } from './Editor'
import { Preview } from './Preview'
import { ShareModal } from './ShareModal'

type Tab = 'html' | 'css' | 'js'
type Open = { camper: Camper; pen: CamperPenSummary }

/**
 * Instructor roster of every camper and the lesson work they've saved. Pick a
 * saved pen to view it live and remotely fix it — saving overwrites that
 * camper's copy for the lesson.
 */
export function CamperWork() {
  const [campers, setCampers] = useState<Camper[]>([])
  const [err, setErr] = useState<string | null>(null)
  const [open, setOpen] = useState<Open | null>(null)
  const [shareTarget, setShareTarget] = useState<{
    url: string
    username: string
    email: string
  } | null>(null)
  const [resetting, setResetting] = useState<
    Record<string, 'busy' | 'done' | 'error'>
  >({})

  const refresh = async () => {
    try {
      setCampers(await adminListCampers())
      setErr(null)
    } catch (e) {
      console.error(e)
      setErr('Could not load campers.')
    }
  }

  useEffect(() => {
    refresh()
  }, [])

  // Star/unstar a pen for the public showcase. Optimistic — revert on failure.
  const toggleFeature = async (penId: string, next: boolean) => {
    setCampers((cs) =>
      cs.map((c) => ({
        ...c,
        pens: c.pens.map((p) =>
          p.id === penId ? { ...p, featured: next } : p,
        ),
      })),
    )
    try {
      await adminFeaturePen(penId, next)
    } catch (e) {
      console.error(e)
      refresh()
    }
  }

  // Instructor-mediated forgot-password: clear the camper's password so they
  // pick a new one at next sign-in. Confirmed first, with transient feedback.
  const resetPassword = async (c: Camper) => {
    const who = c.username || c.email
    if (
      !window.confirm(
        `Reset the password for ${who}? They'll choose a new one the next time they sign in.`,
      )
    ) {
      return
    }
    setResetting((r) => ({ ...r, [c.id]: 'busy' }))
    try {
      await adminResetCamperPassword(c.id)
      setResetting((r) => ({ ...r, [c.id]: 'done' }))
      setTimeout(
        () =>
          setResetting(({ [c.id]: _done, ...rest }) => rest),
        2500,
      )
    } catch (e) {
      console.error(e)
      setResetting((r) => ({ ...r, [c.id]: 'error' }))
    }
  }

  if (open) {
    return (
      <CamperEditor
        open={open}
        onClose={() => {
          setOpen(null)
          refresh()
        }}
      />
    )
  }

  // The whole student roster, campers with saved work first, then alphabetical.
  // Showing everyone (not just those with work) keeps password reset reachable
  // for a camper who's locked out before saving anything. Instructors are
  // dropped — they reset via the CLI.
  const students = campers
    .filter((c) => c.role === 'student')
    .sort((a, b) => {
      const aw = (a.pens?.length ?? 0) > 0
      const bw = (b.pens?.length ?? 0) > 0
      if (aw !== bw) return aw ? -1 : 1
      return (a.username || a.email).localeCompare(b.username || b.email)
    })

  return (
    <div className="flex flex-col gap-4">
      {err && <p className="text-sm text-red-400">{err}</p>}
      <p className="text-sm text-neutral-400">
        Every camper and their saved work. Open a project to see it run and fix
        it — saving overwrites their copy. Reset a password if a camper gets
        locked out; they&apos;ll choose a new one next time they sign in.
      </p>
      {students.length === 0 && (
        <p className="text-sm text-neutral-500">No campers yet.</p>
      )}
      {students.map((c) => {
        const status = resetting[c.id]
        return (
          <section
            key={c.id}
            className="border border-neutral-800 rounded-lg overflow-hidden"
          >
            <header className="flex items-center gap-3 px-4 py-2 bg-neutral-900 border-b border-neutral-800">
              <span className="text-sm font-medium">
                {c.username || c.email}
              </span>
              {c.username && (
                <span className="text-xs text-neutral-500">{c.email}</span>
              )}
              <span className="ml-auto text-xs text-neutral-500">
                {c.pens.length} {c.pens.length === 1 ? 'project' : 'projects'}
              </span>
              <button
                onClick={() => resetPassword(c)}
                disabled={status === 'busy'}
                title="Clear this camper's password so they can set a new one"
                className={`text-xs px-2 py-1 rounded border disabled:opacity-40 ${
                  status === 'done'
                    ? 'border-emerald-600 text-emerald-400'
                    : status === 'error'
                      ? 'border-red-600 text-red-400'
                      : 'border-neutral-700 text-neutral-400 hover:bg-neutral-800'
                }`}
              >
                {status === 'busy'
                  ? 'resetting…'
                  : status === 'done'
                    ? 'password reset ✓'
                    : status === 'error'
                      ? 'failed — retry'
                      : 'reset password'}
              </button>
            </header>
            {c.pens.length === 0 ? (
              <p className="px-4 py-2 text-xs text-neutral-600">
                No saved work yet.
              </p>
            ) : (
              <ul>
                {[...c.pens]
                  .sort((a, b) => a.lesson.localeCompare(b.lesson))
                  .map((p) => (
                    <li
                      key={p.lesson}
                      className="flex items-center gap-3 px-4 py-2 border-b border-neutral-900 last:border-b-0"
                    >
                      <span className="text-sm">{p.title || p.lesson}</span>
                      <span className="text-xs text-neutral-600 font-mono">
                        {p.lesson}
                      </span>
                      <span className="ml-auto text-xs text-neutral-500">
                        {fmtWhen(p.updatedAt)}
                      </span>
                      <button
                        onClick={() => toggleFeature(p.id, !p.featured)}
                        title={
                          p.featured
                            ? 'Featured on the public showcase — click to remove'
                            : 'Feature this on the public showcase'
                        }
                        className={`text-xs px-2 py-1 rounded border ${
                          p.featured
                            ? 'border-amber-500 text-amber-400'
                            : 'border-neutral-700 text-neutral-500 hover:bg-neutral-800'
                        }`}
                      >
                        {p.featured ? '★ featured' : '☆ feature'}
                      </button>
                      <button
                        onClick={() =>
                          setShareTarget({
                            url: `${window.location.origin}/s/${p.id}`,
                            username: c.username,
                            email: c.email,
                          })
                        }
                        title="Get a shareable link + printable card for this project"
                        className="text-xs border border-neutral-700 px-2 py-1 rounded hover:bg-neutral-800"
                      >
                        🔗 share
                      </button>
                      <button
                        onClick={() => setOpen({ camper: c, pen: p })}
                        className="text-xs border border-neutral-700 px-2 py-1 rounded hover:bg-neutral-800"
                      >
                        open ↗
                      </button>
                    </li>
                  ))}
              </ul>
            )}
          </section>
        )
      })}

      {shareTarget && (
        <ShareModal
          url={shareTarget.url}
          user={{ username: shareTarget.username, email: shareTarget.email }}
          onClose={() => setShareTarget(null)}
        />
      )}
    </div>
  )
}

function CamperEditor({ open, onClose }: { open: Open; onClose: () => void }) {
  const { camper, pen } = open
  const [tab, setTab] = useState<Tab>('html')
  const [code, setCode] = useState({ html: '', css: '', js: '' })
  const [assetBase, setAssetBase] = useState('')
  const [title, setTitle] = useState(pen.title)
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  const [savedAt, setSavedAt] = useState(false)
  const [refreshKey, setRefreshKey] = useState(0)

  useEffect(() => {
    let cancelled = false
    adminGetCamperPen(camper.id, pen.lesson)
      .then((p) => {
        if (cancelled || !p) return
        setCode({ html: p.html, css: p.css, js: p.js })
        setAssetBase(p.assetBase || '')
        setTitle(p.title || pen.title)
      })
      .catch((e) => {
        console.error(e)
        if (!cancelled) setErr('Could not load this project.')
      })
      .finally(() => !cancelled && setLoading(false))
    return () => {
      cancelled = true
    }
  }, [camper.id, pen.lesson, pen.title])

  const save = async () => {
    setSaving(true)
    setErr(null)
    try {
      await adminFixCamperPen(camper.id, pen.lesson, {
        title,
        html: code.html,
        css: code.css,
        js: code.js,
        assetBase,
      })
      setSavedAt(true)
      setTimeout(() => setSavedAt(false), 2000)
    } catch (e) {
      console.error(e)
      setErr('Save failed — try again.')
    } finally {
      setSaving(false)
    }
  }

  const setLang = (lang: Tab) => (value: string) =>
    setCode((c) => ({ ...c, [lang]: value }))

  return (
    <div className="flex flex-col h-full min-h-0">
      <div className="flex items-center gap-3 px-1 pb-3 flex-wrap">
        <button
          onClick={onClose}
          className="text-xs text-neutral-400 hover:text-neutral-200 border border-neutral-700 px-2 py-1 rounded"
        >
          ← roster
        </button>
        <span className="text-sm font-medium">
          {camper.username || camper.email}
        </span>
        <span className="text-xs text-neutral-600 font-mono">{pen.lesson}</span>
        <span className="ml-auto flex items-center gap-2">
          {err && <span className="text-xs text-red-400">{err}</span>}
          {savedAt && <span className="text-xs text-emerald-400">saved ✓</span>}
          <button
            onClick={save}
            disabled={saving || loading}
            className="text-xs bg-amber-600 hover:bg-amber-500 text-white px-3 py-1 rounded disabled:opacity-40"
          >
            {saving ? 'saving…' : 'save fix'}
          </button>
        </span>
      </div>

      {loading ? (
        <p className="text-sm text-neutral-500 px-1">Loading…</p>
      ) : (
        <div className="flex-1 min-h-0 grid grid-cols-2 gap-3">
          <div className="flex flex-col min-h-0 border border-neutral-800 rounded overflow-hidden">
            <div className="flex border-b border-neutral-800 bg-neutral-900/60">
              {(['html', 'css', 'js'] as Tab[]).map((t) => (
                <button
                  key={t}
                  onClick={() => setTab(t)}
                  className={`px-3 py-1.5 text-xs border-r border-neutral-800 ${
                    tab === t
                      ? 'bg-neutral-900 text-neutral-200'
                      : 'text-neutral-500 hover:text-neutral-300'
                  }`}
                >
                  {fileNameFor(t)}
                </button>
              ))}
            </div>
            <div className="flex-1 min-h-0">
              <Editor lang={tab} value={code[tab]} onChange={setLang(tab)} />
            </div>
          </div>
          <div className="flex flex-col min-h-0 border border-neutral-800 rounded overflow-hidden">
            <div className="flex items-center px-3 py-1.5 text-xs text-neutral-400 border-b border-neutral-800 bg-neutral-900/60">
              preview
              <button
                onClick={() => setRefreshKey((n) => n + 1)}
                className="ml-auto hover:text-neutral-200"
                title="Re-run the preview"
              >
                ↻ refresh
              </button>
            </div>
            <div className="flex-1 min-h-0 bg-white">
              <Preview
                html={code.html}
                css={code.css}
                js={code.js}
                assetBase={assetBase}
                refreshKey={refreshKey}
              />
            </div>
          </div>
        </div>
      )}
    </div>
  )
}

function fileNameFor(t: Tab): string {
  return t === 'html' ? 'index.html' : t === 'css' ? 'styles.css' : 'script.js'
}

function fmtWhen(iso: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  return d.toLocaleString(undefined, {
    month: 'short',
    day: 'numeric',
    hour: 'numeric',
    minute: '2-digit',
  })
}
