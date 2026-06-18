import { useState, type ReactNode } from 'react'
import type { AssetEntry } from '../lib/api'

type FileKind = 'html' | 'css' | 'js'

const editableFiles: { kind: FileKind; name: string; color: string }[] = [
  { kind: 'html', name: 'index.html', color: 'text-orange-400' },
  { kind: 'css', name: 'styles.css', color: 'text-sky-400' },
  { kind: 'js', name: 'script.js', color: 'text-yellow-300' },
]

const COLLAPSE_KEY = 'cc.explorerCollapsed'

type TreeNode = {
  name: string
  entry?: AssetEntry // set on leaf (file) nodes
  children: Map<string, TreeNode>
}

function buildTree(assets: AssetEntry[]): TreeNode {
  const root: TreeNode = { name: '', children: new Map() }
  for (const a of assets) {
    const parts = a.path.split('/')
    let node = root
    parts.forEach((part, i) => {
      let child = node.children.get(part)
      if (!child) {
        child = { name: part, children: new Map() }
        node.children.set(part, child)
      }
      if (i === parts.length - 1) child.entry = a
      node = child
    })
  }
  return root
}

export function FileTree({
  activeTab,
  assetSelected,
  selectedAssetPath,
  onSelectFile,
  assets,
  onSelectAsset,
  footer,
}: {
  activeTab: FileKind
  assetSelected: boolean
  selectedAssetPath: string | null
  onSelectFile: (k: FileKind) => void
  assets: AssetEntry[]
  onSelectAsset: (e: AssetEntry) => void
  footer?: ReactNode
}) {
  const [collapsed, setCollapsed] = useState(
    () => localStorage.getItem(COLLAPSE_KEY) === 'true',
  )
  const toggle = () =>
    setCollapsed((c) => {
      localStorage.setItem(COLLAPSE_KEY, String(!c))
      return !c
    })

  if (collapsed) {
    return (
      <aside className="w-9 shrink-0 bg-neutral-950 border-r border-neutral-800 flex flex-col items-center py-2">
        <button
          onClick={toggle}
          title="Show explorer"
          aria-label="Show explorer"
          aria-expanded={false}
          className="text-neutral-500 hover:text-neutral-200 p-1 rounded hover:bg-neutral-800/60"
        >
          <Chevron open={false} dir="right" />
        </button>
      </aside>
    )
  }

  const tree = buildTree(assets)
  return (
    <aside className="w-52 shrink-0 bg-neutral-950 border-r border-neutral-800 flex flex-col text-sm">
      <div className="px-3 py-2 text-[11px] uppercase tracking-wider text-neutral-500 flex items-center justify-between">
        <span>Explorer</span>
        <button
          onClick={toggle}
          title="Hide explorer"
          aria-label="Hide explorer"
          aria-expanded
          className="text-neutral-500 hover:text-neutral-200 p-0.5 rounded hover:bg-neutral-800/60"
        >
          <Chevron open dir="left" />
        </button>
      </div>
      <div className="px-2 py-1 text-[11px] text-neutral-400 flex items-center gap-1">
        <Chevron open />
        <span>code-camp</span>
      </div>
      <ul className="flex-1 overflow-y-auto">
        {editableFiles.map((f) => (
          <li key={f.kind}>
            <button
              onClick={() => onSelectFile(f.kind)}
              className={
                'w-full flex items-center gap-2 px-3 py-1 pl-6 text-left hover:bg-neutral-800/60 ' +
                (!assetSelected && activeTab === f.kind
                  ? 'bg-neutral-800 text-neutral-50'
                  : 'text-neutral-300')
              }
            >
              <FileIcon className={f.color} />
              <span>{f.name}</span>
            </button>
          </li>
        ))}
        {[...tree.children.values()].map((node) => (
          <TreeRow
            key={node.name}
            node={node}
            depth={1}
            selectedAssetPath={assetSelected ? selectedAssetPath : null}
            onSelectAsset={onSelectAsset}
          />
        ))}
      </ul>
      {footer && <div className="shrink-0 max-h-[45%] overflow-auto">{footer}</div>}
    </aside>
  )
}

function TreeRow({
  node,
  depth,
  selectedAssetPath,
  onSelectAsset,
}: {
  node: TreeNode
  depth: number
  selectedAssetPath: string | null
  onSelectAsset: (e: AssetEntry) => void
}) {
  const [open, setOpen] = useState(true)
  const pad = { paddingLeft: `${depth * 0.75 + 0.75}rem` }

  if (node.entry) {
    const selected = selectedAssetPath === node.entry.path
    return (
      <li>
        <button
          onClick={() => onSelectAsset(node.entry!)}
          style={pad}
          className={
            'w-full flex items-center gap-2 px-3 py-1 text-left hover:bg-neutral-800/60 ' +
            (selected ? 'bg-neutral-800 text-neutral-50' : 'text-neutral-300')
          }
        >
          <ImageIcon />
          <span className="truncate">{node.name}</span>
        </button>
      </li>
    )
  }

  return (
    <li>
      <button
        onClick={() => setOpen((o) => !o)}
        style={pad}
        className="w-full flex items-center gap-1 px-3 py-1 text-left text-neutral-400 hover:bg-neutral-800/60"
      >
        <Chevron open={open} />
        <span>{node.name}</span>
      </button>
      {open && (
        <ul>
          {[...node.children.values()].map((child) => (
            <TreeRow
              key={child.name}
              node={child}
              depth={depth + 1}
              selectedAssetPath={selectedAssetPath}
              onSelectAsset={onSelectAsset}
            />
          ))}
        </ul>
      )}
    </li>
  )
}

/** Read-only preview shown in the editor pane when an asset is selected. */
export function AssetPreview({ entry }: { entry: AssetEntry }) {
  const [copied, setCopied] = useState(false)
  const isImage = entry.contentType.startsWith('image/')
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(entry.path)
      setCopied(true)
      setTimeout(() => setCopied(false), 1500)
    } catch {
      /* clipboard blocked — ignore */
    }
  }
  return (
    <div className="flex flex-col h-full min-h-0 bg-neutral-900">
      <div className="flex items-center gap-2 px-3 py-2 border-b border-neutral-800 text-xs text-neutral-400">
        <span className="font-mono text-neutral-300">{entry.path}</span>
        <span className="text-neutral-600">read-only</span>
        <button
          onClick={copy}
          className="ml-auto border border-neutral-700 px-2 py-0.5 rounded hover:bg-neutral-800"
          title="Copy the path to use in your code"
        >
          {copied ? 'copied ✓' : 'copy path'}
        </button>
      </div>
      <div className="flex-1 min-h-0 overflow-auto grid place-items-center p-4 [background:repeating-conic-gradient(#1a1a1a_0_25%,#222_0_50%)_50%/20px_20px]">
        {isImage ? (
          <img
            src={entry.url}
            alt={entry.path}
            className="max-w-full max-h-full object-contain"
          />
        ) : (
          <a
            href={entry.url}
            target="_blank"
            rel="noreferrer"
            className="text-sky-400 underline text-sm"
          >
            open {entry.path}
          </a>
        )}
      </div>
    </div>
  )
}

function Chevron({ open, dir }: { open: boolean; dir?: 'left' | 'right' }) {
  // Default (folder) behavior rotates by open state. `dir` forces a fixed
  // left/right point for the explorer collapse toggle.
  const rot =
    dir === 'left' ? 'rotate-90' : dir === 'right' ? '-rotate-90' : open ? '' : '-rotate-90'
  return (
    <svg width="10" height="10" viewBox="0 0 16 16" className={'text-neutral-500 shrink-0 ' + rot}>
      <path fill="currentColor" d="M3 5l5 6 5-6z" />
    </svg>
  )
}

function FileIcon({ className }: { className: string }) {
  return (
    <svg width="14" height="14" viewBox="0 0 16 16" className={'shrink-0 ' + className}>
      <path
        fill="currentColor"
        d="M9 1H3a1 1 0 0 0-1 1v12a1 1 0 0 0 1 1h10a1 1 0 0 0 1-1V6L9 1zm0 1.5L12.5 6H9V2.5z"
      />
    </svg>
  )
}

function ImageIcon() {
  return (
    <svg width="14" height="14" viewBox="0 0 16 16" className="shrink-0 text-emerald-400">
      <path
        fill="currentColor"
        d="M2 3a1 1 0 0 1 1-1h10a1 1 0 0 1 1 1v10a1 1 0 0 1-1 1H3a1 1 0 0 1-1-1V3zm2 8l2.5-3 1.5 1.8L10.5 6 13 11H4z"
      />
    </svg>
  )
}
