import { useEffect, useState } from 'react'
import { listLessonSnippets, type Snippet } from '../lib/api'

/**
 * Camper-facing list of instructor-curated code snippets for the current
 * lesson, grouped by folder. Content is shown read-only (rendered as text, never
 * as markup) with a Copy button so campers can paste bits into their own files.
 */
export function SnippetsPanel({ lesson }: { lesson: string }) {
  const [snippets, setSnippets] = useState<Snippet[]>([])
  const [openId, setOpenId] = useState<string | null>(null)
  const [copiedId, setCopiedId] = useState<string | null>(null)

  useEffect(() => {
    let cancelled = false
    if (!lesson) {
      setSnippets([])
      return
    }
    listLessonSnippets(lesson)
      .then((s) => !cancelled && setSnippets(s))
      .catch(() => !cancelled && setSnippets([]))
    return () => {
      cancelled = true
    }
  }, [lesson])

  if (snippets.length === 0) return null

  const copy = (s: Snippet) => {
    void navigator.clipboard?.writeText(s.content).catch(() => {})
    setCopiedId(s.id)
    setTimeout(() => setCopiedId((id) => (id === s.id ? null : id)), 1500)
  }

  // Group by folder, preserving the (folder, name) order the API returned.
  const groups = new Map<string, Snippet[]>()
  for (const s of snippets) {
    const key = s.folder || ''
    if (!groups.has(key)) groups.set(key, [])
    groups.get(key)!.push(s)
  }

  return (
    <div className="border-t border-neutral-800 overflow-auto text-sm">
      <div className="px-3 py-2 text-xs uppercase tracking-wide text-neutral-500">
        Snippets
      </div>
      {[...groups.entries()].map(([folder, items]) => (
        <div key={folder || '_root'}>
          {folder && (
            <div className="px-3 py-1 text-xs text-neutral-500 font-mono">
              📁 {folder}
            </div>
          )}
          {items.map((s) => (
            <div key={s.id} className="border-b border-neutral-900 last:border-b-0">
              <div className="flex items-center gap-2 px-3 py-1.5">
                <button
                  onClick={() => setOpenId((id) => (id === s.id ? null : s.id))}
                  className="flex-1 text-left truncate hover:text-neutral-100 text-neutral-300"
                  title="Show snippet"
                >
                  <span className="text-neutral-600 mr-1">
                    {openId === s.id ? '▾' : '▸'}
                  </span>
                  {s.name}
                </button>
                <span className="text-[10px] uppercase text-neutral-600">
                  {s.language}
                </span>
                <button
                  onClick={() => copy(s)}
                  className="text-xs border border-neutral-700 px-2 py-0.5 rounded hover:bg-neutral-800 text-neutral-300"
                >
                  {copiedId === s.id ? 'copied ✓' : 'copy'}
                </button>
              </div>
              {openId === s.id && (
                // Rendered as text content — React escapes it; never interpreted
                // as HTML, so snippet markup can't execute here.
                <pre className="px-3 pb-2 text-xs text-neutral-400 whitespace-pre-wrap break-words font-mono max-h-60 overflow-auto">
                  {s.content}
                </pre>
              )}
            </div>
          ))}
        </div>
      ))}
    </div>
  )
}
