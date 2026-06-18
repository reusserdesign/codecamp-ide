import { useEffect, useState, type ReactNode } from 'react'
import {
  adminCreateLesson,
  adminDeleteLesson,
  adminGetSettings,
  adminRenameGroup,
  adminRenameLesson,
  adminReorderLessons,
  adminSetLessonLock,
  adminSetSignupPaused,
  getLesson,
  listLessons,
  type LessonSummary,
} from '../lib/api'
import { CamperWork } from './CamperWork'
import { LessonStarterEditor } from './LessonStarterEditor'

type AdminTab = 'lessons' | 'campers' | 'settings'

/**
 * Instructor controls. Two tabs: lock/unlock + edit lesson starters, and a
 * camper roster for viewing and remotely fixing saved work.
 */
export function AdminPanel({ onClose }: { onClose: () => void }) {
  const [tab, setTab] = useState<AdminTab>('lessons')
  const [editing, setEditing] = useState<LessonSummary | null>(null)

  return (
    <div className="h-full flex flex-col bg-neutral-950 text-neutral-200">
      <div className="flex items-center gap-3 px-6 py-3 border-b border-neutral-800">
        <h1 className="text-lg font-semibold">Instructor Controls</h1>
        {!editing && (
          <nav className="flex gap-1 ml-2">
            <TabButton active={tab === 'lessons'} onClick={() => setTab('lessons')}>
              Lessons
            </TabButton>
            <TabButton active={tab === 'campers'} onClick={() => setTab('campers')}>
              Campers
            </TabButton>
            <TabButton active={tab === 'settings'} onClick={() => setTab('settings')}>
              Settings
            </TabButton>
          </nav>
        )}
        <button
          onClick={onClose}
          className="ml-auto text-xs text-neutral-400 hover:text-neutral-200 border border-neutral-700 px-2 py-1 rounded"
        >
          ← back to editor
        </button>
      </div>
      <div className="flex-1 min-h-0 overflow-auto">
        {editing ? (
          <div className="max-w-6xl mx-auto p-6 h-full">
            <LessonStarterEditor lesson={editing} onClose={() => setEditing(null)} />
          </div>
        ) : tab === 'lessons' ? (
          <div className="max-w-2xl mx-auto p-6">
            <LessonLocks onEdit={setEditing} />
          </div>
        ) : tab === 'campers' ? (
          <div className="max-w-6xl mx-auto p-6 h-full">
            <CamperWork />
          </div>
        ) : (
          <div className="max-w-2xl mx-auto p-6">
            <SettingsPanel />
          </div>
        )}
      </div>
    </div>
  )
}

function TabButton({
  active,
  onClick,
  children,
}: {
  active: boolean
  onClick: () => void
  children: ReactNode
}) {
  return (
    <button
      onClick={onClick}
      className={`text-sm px-3 py-1 rounded ${
        active
          ? 'bg-neutral-800 text-neutral-100'
          : 'text-neutral-400 hover:text-neutral-200'
      }`}
    >
      {children}
    </button>
  )
}

/**
 * Camp-ops settings: pause new signups (strangers then get a 404, existing
 * accounts unaffected) and a pointer to the public showcase gallery.
 */
function SettingsPanel() {
  const [paused, setPaused] = useState<boolean | null>(null)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)

  useEffect(() => {
    adminGetSettings()
      .then((s) => setPaused(s.signupPaused))
      .catch(() => setErr('Could not load settings.'))
  }, [])

  const toggle = async () => {
    if (paused === null) return
    const next = !paused
    setBusy(true)
    setErr(null)
    setPaused(next) // optimistic
    try {
      await adminSetSignupPaused(next)
    } catch (e) {
      console.error(e)
      setPaused(!next)
      setErr('Could not save — try again.')
    } finally {
      setBusy(false)
    }
  }

  const showcaseUrl = `${window.location.origin}/showcase`

  return (
    <div className="flex flex-col gap-8">
      {err && <p className="text-sm text-red-400">{err}</p>}

      <section className="flex flex-col gap-2">
        <h2 className="text-sm font-semibold text-neutral-200">Signups</h2>
        <p className="text-sm text-neutral-400">
          When paused, anyone without an account gets a 404 — no new email
          signups and no first-time single sign-on. Campers and staff who
          already have an account keep working.
        </p>
        <button
          onClick={toggle}
          disabled={busy || paused === null}
          className={`mt-1 self-start text-sm px-3 py-1.5 rounded border disabled:opacity-40 ${
            paused
              ? 'border-amber-500 text-amber-400 hover:bg-amber-500/10'
              : 'border-emerald-600 text-emerald-400 hover:bg-emerald-600/10'
          }`}
        >
          {paused === null
            ? 'Loading…'
            : paused
              ? '⏸ Signups paused — click to reopen'
              : '● Signups open — click to pause'}
        </button>
      </section>

      <section className="flex flex-col gap-2">
        <h2 className="text-sm font-semibold text-neutral-200">Showcase</h2>
        <p className="text-sm text-neutral-400">
          Public gallery of work you&apos;ve starred (☆ on the Campers tab). No
          login, no camper names — safe to put on a screen or share with
          parents.
        </p>
        <a
          href={showcaseUrl}
          target="_blank"
          rel="noreferrer"
          className="self-start text-sm text-sky-400 hover:text-sky-300 underline"
        >
          {showcaseUrl} ↗
        </a>
      </section>
    </div>
  )
}

type Group = { label: string; pos: number; lessons: LessonSummary[] }

function groupLessons(lessons: LessonSummary[]): Group[] {
  const map = new Map<string, Group>()
  for (const l of lessons) {
    const g = map.get(l.groupLabel) ?? { label: l.groupLabel, pos: l.groupPos, lessons: [] }
    g.lessons.push(l)
    map.set(l.groupLabel, g)
  }
  return [...map.values()].sort((a, b) => a.pos - b.pos)
}

/** Manage lessons: lock/unlock, edit starters, rename groups, add and delete
 * lessons. Locked lessons show disabled in the campers' picker and 403. */
function LessonLocks({ onEdit }: { onEdit: (l: LessonSummary) => void }) {
  const [lessons, setLessons] = useState<LessonSummary[]>([])
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  const [adding, setAdding] = useState(false)

  const refresh = async () => {
    try {
      setLessons(await listLessons())
      setErr(null)
    } catch (e) {
      console.error(e)
      setErr('Could not load lessons.')
    }
  }

  useEffect(() => {
    refresh()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const mutate = async (fn: () => Promise<void>) => {
    setBusy(true)
    try {
      await fn()
      await refresh()
    } catch (e) {
      console.error(e)
      setErr('Update failed — try again.')
    } finally {
      setBusy(false)
    }
  }

  const toggleLesson = (l: LessonSummary) =>
    mutate(() => adminSetLessonLock(l.slug, !l.locked))
  const setGroupLock = (g: Group, locked: boolean) =>
    mutate(async () => {
      for (const l of g.lessons) await adminSetLessonLock(l.slug, locked)
    })
  const renameGroup = (g: Group) => {
    const to = window.prompt('Rename group:', g.label)?.trim()
    if (!to || to === g.label) return
    mutate(() => adminRenameGroup(g.label, to, g.pos))
  }
  const removeLesson = (l: LessonSummary) => {
    if (!window.confirm(`Delete "${l.title}"? Campers' saved work for it is also removed.`)) return
    mutate(() => adminDeleteLesson(l.slug))
  }
  const renameLesson = (l: LessonSummary) => {
    const to = window.prompt('Rename lesson:', l.title)?.trim()
    if (!to || to === l.title) return
    mutate(() => adminRenameLesson(l.slug, to))
  }
  const move = (g: Group, index: number, dir: -1 | 1) => {
    const j = index + dir
    if (j < 0 || j >= g.lessons.length) return
    const order = g.lessons.map((l) => l.slug)
    ;[order[index], order[j]] = [order[j], order[index]]
    mutate(() => adminReorderLessons(order))
  }

  const groups = groupLessons(lessons)

  return (
    <div className="flex flex-col gap-6">
      <div className="flex items-center gap-3">
        <p className="text-sm text-neutral-400">
          Lock/unlock, edit starters, rename groups, add or delete lessons.
          Locked lessons are greyed out for campers.
        </p>
        <button
          onClick={() => setAdding((v) => !v)}
          className="ml-auto shrink-0 text-xs border border-emerald-700 text-emerald-300 px-2 py-1 rounded hover:bg-emerald-900/30"
        >
          {adding ? 'cancel' : '+ Add lesson'}
        </button>
      </div>
      {err && <p className="text-sm text-red-400">{err}</p>}

      {adding && (
        <AddLessonForm
          groups={groups}
          lessons={lessons}
          onDone={async () => {
            setAdding(false)
            await refresh()
          }}
        />
      )}

      {groups.map((g) => {
        const allLocked = g.lessons.every((l) => l.locked)
        const noneLocked = g.lessons.every((l) => !l.locked)
        return (
          <section key={g.label} className="border border-neutral-800 rounded-lg overflow-hidden">
            <header className="flex items-center gap-3 px-4 py-2 bg-neutral-900 border-b border-neutral-800">
              <span className="text-sm font-medium">{g.label}</span>
              <button
                onClick={() => renameGroup(g)}
                disabled={busy}
                className="text-xs text-neutral-500 hover:text-neutral-300"
                title="Rename this group"
              >
                ✎
              </button>
              <span className="ml-auto flex gap-2">
                <button
                  onClick={() => setGroupLock(g, true)}
                  disabled={busy || allLocked}
                  className="text-xs border border-neutral-700 px-2 py-1 rounded disabled:opacity-40 hover:bg-neutral-800"
                >
                  🔒 Lock all
                </button>
                <button
                  onClick={() => setGroupLock(g, false)}
                  disabled={busy || noneLocked}
                  className="text-xs border border-neutral-700 px-2 py-1 rounded disabled:opacity-40 hover:bg-neutral-800"
                >
                  🔓 Unlock all
                </button>
              </span>
            </header>
            <ul>
              {g.lessons.map((l, i) => (
                <li
                  key={l.slug}
                  className="flex items-center gap-3 px-4 py-2 border-b border-neutral-900 last:border-b-0"
                >
                  <span className="flex flex-col leading-none text-neutral-500">
                    <button
                      onClick={() => move(g, i, -1)}
                      disabled={busy || i === 0}
                      className="hover:text-neutral-200 disabled:opacity-20 text-[10px]"
                      title="Move up"
                    >
                      ▲
                    </button>
                    <button
                      onClick={() => move(g, i, 1)}
                      disabled={busy || i === g.lessons.length - 1}
                      className="hover:text-neutral-200 disabled:opacity-20 text-[10px]"
                      title="Move down"
                    >
                      ▼
                    </button>
                  </span>
                  <span className={`text-sm ${l.locked ? 'text-neutral-500' : ''}`}>
                    {l.title}
                  </span>
                  <button
                    onClick={() => renameLesson(l)}
                    disabled={busy}
                    className="text-xs text-neutral-500 hover:text-neutral-300"
                    title="Rename this lesson"
                  >
                    ✎
                  </button>
                  <button
                    onClick={() => removeLesson(l)}
                    disabled={busy}
                    className="ml-auto text-xs text-red-400/70 hover:text-red-300 border border-neutral-800 px-2 py-1 rounded"
                    title="Delete this lesson"
                  >
                    🗑
                  </button>
                  <button
                    onClick={() => onEdit(l)}
                    className="text-xs text-neutral-400 hover:text-neutral-200 border border-neutral-700 px-2 py-1 rounded"
                    title="Edit this lesson's starter code"
                  >
                    ✎ edit starter
                  </button>
                  <button
                    onClick={() => toggleLesson(l)}
                    disabled={busy}
                    role="switch"
                    aria-checked={!l.locked}
                    title={l.locked ? 'Unlock lesson' : 'Lock lesson'}
                    className={`w-12 h-6 rounded-full relative transition-colors ${
                      l.locked ? 'bg-neutral-700' : 'bg-emerald-600'
                    } disabled:opacity-50`}
                  >
                    <span
                      className={`absolute top-0.5 w-5 h-5 rounded-full bg-white transition-all ${
                        l.locked ? 'left-0.5' : 'left-6'
                      }`}
                    />
                  </button>
                  <span className="text-xs w-14 text-neutral-400">
                    {l.locked ? 'locked' : 'open'}
                  </span>
                </li>
              ))}
            </ul>
          </section>
        )
      })}
    </div>
  )
}

function slugify(s: string): string {
  return s.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '')
}

function AddLessonForm({
  groups,
  lessons,
  onDone,
}: {
  groups: Group[]
  lessons: LessonSummary[]
  onDone: () => void
}) {
  const [title, setTitle] = useState('')
  const [slug, setSlug] = useState('')
  const [groupChoice, setGroupChoice] = useState(groups[0]?.label ?? '__new')
  const [newGroup, setNewGroup] = useState('')
  const [dupFrom, setDupFrom] = useState('') // slug to copy, or '' for blank
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)

  const isNewGroup = groupChoice === '__new'
  const finalSlug = slug || slugify(title)

  const submit = async () => {
    setErr(null)
    const groupLabel = isNewGroup ? newGroup.trim() : groupChoice
    if (!title.trim() || !groupLabel || !finalSlug) {
      setErr('Title, group, and slug are required.')
      return
    }
    // Guard against pasting code into the title: markup slugifies into a long
    // garbage slug (e.g. "lesson-1-doctype-html-head-element") that passes the
    // server's [a-z0-9-] check and creates a real but broken lesson. Paste code
    // into the editor, not the title.
    if (/[<>]/.test(title)) {
      setErr('Title can’t contain markup (< or >). Paste code into the editor, not the title.')
      return
    }
    if (finalSlug.length > 80) {
      setErr(`Slug is too long (${finalSlug.length} chars) — set a short url id.`)
      return
    }
    // New groups go after the last existing group.
    const groupPos = isNewGroup
      ? (groups.at(-1)?.pos ?? 0) + 1
      : (groups.find((g) => g.label === groupLabel)?.pos ?? 1)
    setBusy(true)
    try {
      let code = { html: '', css: '', js: '' }
      let assetBase: string | undefined
      if (dupFrom) {
        const src = await getLesson(dupFrom)
        code = { html: src.html, css: src.css, js: src.js }
        // Share the source's asset scope so its relative image refs resolve in
        // the copy (otherwise the duplicate's first upload reassigns the base
        // and every inherited assets/… path 404s).
        assetBase = src.assetBase
      }
      await adminCreateLesson({ slug: finalSlug, title: title.trim(), groupLabel, groupPos, ...code, assetBase })
      onDone()
    } catch (e) {
      console.error(e)
      setErr(e instanceof Error ? e.message : 'Could not create lesson.')
    } finally {
      setBusy(false)
    }
  }

  const field = 'bg-neutral-900 border border-neutral-700 text-sm px-2 py-1 rounded text-neutral-200'
  return (
    <section className="border border-emerald-800/50 rounded-lg p-4 flex flex-col gap-3">
      <h2 className="text-sm font-medium text-emerald-300">New lesson</h2>
      {err && <p className="text-xs text-red-400">{err}</p>}
      <label className="flex flex-col gap-1 text-xs text-neutral-400">
        Title
        <input
          className={field}
          value={title}
          onChange={(e) => setTitle(e.target.value)}
          placeholder="e.g. Flexbox Basics"
        />
      </label>
      <label className="flex flex-col gap-1 text-xs text-neutral-400">
        Slug <span className="text-neutral-600">(url id; auto from title)</span>
        <input
          className={field}
          value={finalSlug}
          onChange={(e) => setSlug(slugify(e.target.value))}
          placeholder="flexbox-basics"
        />
      </label>
      <label className="flex flex-col gap-1 text-xs text-neutral-400">
        Group
        <select className={field} value={groupChoice} onChange={(e) => setGroupChoice(e.target.value)}>
          {groups.map((g) => (
            <option key={g.label} value={g.label}>
              {g.label}
            </option>
          ))}
          <option value="__new">+ New group…</option>
        </select>
      </label>
      {isNewGroup && (
        <label className="flex flex-col gap-1 text-xs text-neutral-400">
          New group name
          <input
            className={field}
            value={newGroup}
            onChange={(e) => setNewGroup(e.target.value)}
            placeholder="e.g. Day 2 — Part 2"
          />
        </label>
      )}
      <label className="flex flex-col gap-1 text-xs text-neutral-400">
        Starter
        <select className={field} value={dupFrom} onChange={(e) => setDupFrom(e.target.value)}>
          <option value="">Blank</option>
          {lessons.map((l) => (
            <option key={l.slug} value={l.slug}>
              Copy from: {l.title}
            </option>
          ))}
        </select>
      </label>
      <button
        onClick={submit}
        disabled={busy}
        className="self-start text-xs bg-emerald-600 hover:bg-emerald-500 text-white px-3 py-1.5 rounded disabled:opacity-40"
      >
        {busy ? 'creating…' : 'Create lesson'}
      </button>
    </section>
  )
}
