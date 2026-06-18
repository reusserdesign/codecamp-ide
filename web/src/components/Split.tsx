import { useEffect, useRef, useState, type ReactNode } from 'react'

const STORAGE_KEY = 'cc.splitPct'
const MIN_PCT = 15
const MAX_PCT = 85

export function Split({
  left,
  right,
}: {
  left: ReactNode
  right: ReactNode
}) {
  const [pct, setPct] = useState<number>(() => {
    const raw = parseFloat(localStorage.getItem(STORAGE_KEY) || '')
    return Number.isFinite(raw) && raw >= MIN_PCT && raw <= MAX_PCT ? raw : 50
  })
  const containerRef = useRef<HTMLDivElement>(null)
  const pctRef = useRef(pct)
  pctRef.current = pct
  const dragging = useRef(false)

  useEffect(() => {
    const onMove = (e: MouseEvent) => {
      if (!dragging.current || !containerRef.current) return
      const rect = containerRef.current.getBoundingClientRect()
      const next = clamp(
        ((e.clientX - rect.left) / rect.width) * 100,
        MIN_PCT,
        MAX_PCT,
      )
      setPct(next)
    }
    const onUp = () => {
      if (!dragging.current) return
      dragging.current = false
      document.body.style.cursor = ''
      // Block iframe pointer-events re-enabled.
      document.body.classList.remove('cc-dragging')
      localStorage.setItem(STORAGE_KEY, String(pctRef.current))
    }
    window.addEventListener('mousemove', onMove)
    window.addEventListener('mouseup', onUp)
    return () => {
      window.removeEventListener('mousemove', onMove)
      window.removeEventListener('mouseup', onUp)
    }
  }, [])

  const startDrag = (e: React.MouseEvent) => {
    e.preventDefault()
    dragging.current = true
    document.body.style.cursor = 'col-resize'
    // The preview iframe steals mousemove events while the cursor is over it;
    // a body-level class lets us block its pointer events during the drag.
    document.body.classList.add('cc-dragging')
  }

  return (
    <div ref={containerRef} className="flex-1 flex min-h-0">
      <div
        style={{ width: `${pct}%` }}
        className="flex flex-col border-r border-neutral-800 min-h-0"
      >
        {left}
      </div>
      <div
        onMouseDown={startDrag}
        role="separator"
        aria-orientation="vertical"
        className="w-1 cursor-col-resize bg-neutral-800 hover:bg-neutral-600 active:bg-neutral-500 shrink-0"
      />
      <div style={{ width: `calc(100% - ${pct}% - 0.25rem)` }} className="min-h-0">
        {right}
      </div>
    </div>
  )
}

function clamp(n: number, min: number, max: number): number {
  return Math.max(min, Math.min(max, n))
}
