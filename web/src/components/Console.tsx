export type ConsoleLevel = 'log' | 'info' | 'warn' | 'error' | 'debug'

export type ConsoleEntry = {
  id: number
  level: ConsoleLevel
  message: string
}

const levelStyles: Record<ConsoleLevel, string> = {
  log: 'text-neutral-200',
  info: 'text-sky-300',
  debug: 'text-neutral-400',
  warn: 'text-amber-300',
  error: 'text-red-400',
}

export function Console({
  entries,
  onClear,
}: {
  entries: ConsoleEntry[]
  onClear: () => void
}) {
  return (
    <div className="flex flex-col h-full bg-neutral-950 border-t border-neutral-800 min-h-0">
      <div className="flex items-center justify-between px-3 py-1 border-b border-neutral-800 bg-neutral-900/60">
        <span className="text-xs text-neutral-400 uppercase tracking-wide">
          Console
        </span>
        <button
          onClick={onClear}
          className="text-xs text-neutral-500 hover:text-neutral-200"
        >
          clear
        </button>
      </div>
      <div className="flex-1 overflow-auto font-mono text-xs leading-relaxed px-3 py-2 space-y-0.5">
        {entries.length === 0 ? (
          <p className="text-neutral-600 italic">
            console.log output will appear here…
          </p>
        ) : (
          entries.map((e) => (
            <div
              key={e.id}
              className={`whitespace-pre-wrap break-words ${levelStyles[e.level]}`}
            >
              {e.message}
            </div>
          ))
        )}
      </div>
    </div>
  )
}
