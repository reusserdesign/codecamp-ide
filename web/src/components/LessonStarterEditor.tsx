import { useEffect, useRef, useState } from 'react'
import {
  adminDeleteLessonAsset,
  adminDeleteSnippet,
  adminUpdateLesson,
  adminUploadLessonAsset,
  adminUploadSnippet,
  getLesson,
  listLessonAssets,
  listLessonSnippets,
  type AssetEntry,
  type LessonSummary,
  type Snippet,
} from '../lib/api'
import { Editor } from './Editor'
import { Preview } from './Preview'

type Tab = 'html' | 'css' | 'js'

/**
 * Instructor editor for a lesson's *starter* content (the `lessons` row), as
 * opposed to a camper's saved pen. Saving here changes what every camper who
 * hasn't started the lesson will load — for prepping/customizing before campers
 * arrive. Edits survive deploys (seeder is seed-if-absent).
 */
export function LessonStarterEditor({
  lesson,
  onClose,
}: {
  lesson: LessonSummary
  onClose: () => void
}) {
  const [tab, setTab] = useState<Tab>('html')
  const [code, setCode] = useState({ html: '', css: '', js: '' })
  const [assetBase, setAssetBase] = useState('')
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  const [savedAt, setSavedAt] = useState(false)
  const [refreshKey, setRefreshKey] = useState(0)
  const [assets, setAssets] = useState<AssetEntry[]>([])
  const [assetBusy, setAssetBusy] = useState(false)
  const [folder, setFolder] = useState('')
  const fileRef = useRef<HTMLInputElement>(null)
  const [snippets, setSnippets] = useState<Snippet[]>([])
  const [snippetFolder, setSnippetFolder] = useState('')
  const [snippetBusy, setSnippetBusy] = useState(false)
  const snippetRef = useRef<HTMLInputElement>(null)

  const loadAssets = () =>
    listLessonAssets(lesson.slug).then(setAssets).catch(() => setAssets([]))
  const loadSnippets = () =>
    listLessonSnippets(lesson.slug).then(setSnippets).catch(() => setSnippets([]))

  useEffect(() => {
    let cancelled = false
    getLesson(lesson.slug)
      .then((l) => {
        if (cancelled) return
        setCode({ html: l.html, css: l.css, js: l.js })
        setAssetBase(l.assetBase || '')
      })
      .catch((e) => {
        console.error(e)
        if (!cancelled) setErr('Could not load this lesson.')
      })
      .finally(() => !cancelled && setLoading(false))
    loadAssets()
    loadSnippets()
    return () => {
      cancelled = true
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [lesson.slug])

  const onUpload = async (file: File) => {
    setAssetBusy(true)
    setErr(null)
    try {
      await adminUploadLessonAsset(lesson.slug, file, folder)
      // First upload to a base-less lesson assigns an assetBase — refresh it so
      // the preview can resolve relative paths.
      const l = await getLesson(lesson.slug)
      setAssetBase(l.assetBase || '')
      await loadAssets()
      setRefreshKey((n) => n + 1)
    } catch (e) {
      console.error(e)
      setErr(e instanceof Error ? e.message : 'Upload failed.')
    } finally {
      setAssetBusy(false)
      if (fileRef.current) fileRef.current.value = ''
    }
  }

  const removeAsset = async (a: AssetEntry) => {
    if (!window.confirm(`Delete ${a.path}?`)) return
    setAssetBusy(true)
    try {
      await adminDeleteLessonAsset(lesson.slug, a.path)
      await loadAssets()
      setRefreshKey((n) => n + 1)
    } catch (e) {
      console.error(e)
      setErr('Could not delete that asset.')
    } finally {
      setAssetBusy(false)
    }
  }

  const onUploadSnippet = async (file: File) => {
    setSnippetBusy(true)
    setErr(null)
    try {
      await adminUploadSnippet(lesson.slug, file, snippetFolder)
      await loadSnippets()
    } catch (e) {
      console.error(e)
      setErr(e instanceof Error ? e.message : 'Snippet upload failed.')
    } finally {
      setSnippetBusy(false)
      if (snippetRef.current) snippetRef.current.value = ''
    }
  }

  const removeSnippet = async (s: Snippet) => {
    const label = s.folder ? `${s.folder}/${s.name}` : s.name
    if (!window.confirm(`Delete snippet ${label}?`)) return
    setSnippetBusy(true)
    try {
      await adminDeleteSnippet(lesson.slug, s.id)
      await loadSnippets()
    } catch (e) {
      console.error(e)
      setErr('Could not delete that snippet.')
    } finally {
      setSnippetBusy(false)
    }
  }

  const save = async () => {
    setSaving(true)
    setErr(null)
    try {
      await adminUpdateLesson(lesson.slug, {
        title: lesson.title,
        html: code.html,
        css: code.css,
        js: code.js,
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
          ← lessons
        </button>
        <span className="text-sm font-medium">{lesson.title}</span>
        <span className="text-xs text-neutral-600 font-mono">{lesson.slug}</span>
        <span className="text-xs text-amber-400/80">editing starter</span>
        <span className="ml-auto flex items-center gap-2">
          {err && <span className="text-xs text-red-400">{err}</span>}
          {savedAt && <span className="text-xs text-emerald-400">saved ✓</span>}
          <button
            onClick={save}
            disabled={saving || loading}
            className="text-xs bg-amber-600 hover:bg-amber-500 text-white px-3 py-1 rounded disabled:opacity-40"
          >
            {saving ? 'saving…' : 'save starter'}
          </button>
        </span>
      </div>

      <div className="mb-3 border border-neutral-800 rounded px-3 py-2 flex items-center gap-2 flex-wrap">
        <span className="text-xs text-neutral-400">Assets:</span>
        {assets.length === 0 && (
          <span className="text-xs text-neutral-600">none yet</span>
        )}
        {assets.map((a) => (
          <span
            key={a.path}
            className="inline-flex items-center gap-1 text-xs bg-neutral-900 border border-neutral-700 rounded px-2 py-1"
          >
            <button
              onClick={() => navigator.clipboard?.writeText(a.path)}
              className="font-mono hover:text-neutral-200"
              title="Copy the path to use in code"
            >
              {a.path}
            </button>
            <button
              onClick={() => removeAsset(a)}
              disabled={assetBusy}
              className="text-red-400/70 hover:text-red-300"
              title="Delete asset"
            >
              ✕
            </button>
          </span>
        ))}
        <input
          ref={fileRef}
          type="file"
          accept="image/png,image/jpeg,image/gif,image/webp,image/avif,image/bmp,image/x-icon,audio/*,video/mp4,video/webm,.woff,.woff2,.ttf,.otf,application/pdf"
          className="hidden"
          onChange={(e) => {
            const f = e.target.files?.[0]
            if (f) void onUpload(f)
          }}
        />
        <input
          value={folder}
          onChange={(e) => setFolder(e.target.value)}
          placeholder="folder (optional, e.g. assets/backgrounds)"
          className="ml-auto w-56 bg-neutral-900 border border-neutral-700 text-xs px-2 py-1 rounded text-neutral-200 placeholder:text-neutral-600"
          title="Subfolder to upload into; leave blank for the lesson root"
        />
        <button
          onClick={() => fileRef.current?.click()}
          disabled={assetBusy}
          className="text-xs border border-emerald-700 text-emerald-300 px-2 py-1 rounded hover:bg-emerald-900/30 disabled:opacity-40"
        >
          {assetBusy ? 'uploading…' : '+ Upload file'}
        </button>
      </div>

      <div className="mb-3 border border-neutral-800 rounded px-3 py-2 flex items-center gap-2 flex-wrap">
        <span className="text-xs text-neutral-400">Snippets:</span>
        {snippets.length === 0 && (
          <span className="text-xs text-neutral-600">none yet</span>
        )}
        {snippets.map((s) => (
          <span
            key={s.id}
            className="inline-flex items-center gap-1 text-xs bg-neutral-900 border border-neutral-700 rounded px-2 py-1"
          >
            <span className="font-mono" title="Campers copy this snippet">
              {s.folder ? `${s.folder}/${s.name}` : s.name}
            </span>
            <button
              onClick={() => removeSnippet(s)}
              disabled={snippetBusy}
              className="text-red-400/70 hover:text-red-300"
              title="Delete snippet"
            >
              ✕
            </button>
          </span>
        ))}
        <input
          ref={snippetRef}
          type="file"
          accept=".html,.htm,.css,.js,.mjs,.txt,text/html,text/css,text/javascript,text/plain"
          className="hidden"
          onChange={(e) => {
            const f = e.target.files?.[0]
            if (f) void onUploadSnippet(f)
          }}
        />
        <input
          value={snippetFolder}
          onChange={(e) => setSnippetFolder(e.target.value)}
          placeholder="folder (optional, e.g. buttons)"
          className="ml-auto w-56 bg-neutral-900 border border-neutral-700 text-xs px-2 py-1 rounded text-neutral-200 placeholder:text-neutral-600"
          title="Folder to group this snippet under; leave blank for the root"
        />
        <button
          onClick={() => snippetRef.current?.click()}
          disabled={snippetBusy}
          className="text-xs border border-sky-700 text-sky-300 px-2 py-1 rounded hover:bg-sky-900/30 disabled:opacity-40"
          title="Upload a .html/.css/.js/.txt file for campers to copy-paste"
        >
          {snippetBusy ? 'uploading…' : '+ Upload snippet'}
        </button>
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
