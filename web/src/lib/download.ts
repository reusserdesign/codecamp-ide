import type { AssetEntry } from './api'

function slugify(name: string): string {
  return (
    name
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, '-')
      .replace(/^-+|-+$/g, '') || 'my-project'
  )
}

/**
 * Download the project as a real .zip: index.html, styles.css, script.js and an
 * assets/ folder — the same files the camper edits, laid out as a normal static
 * site that opens by double-clicking index.html. The HTML keeps the camper's own
 * <link href="styles.css"> / <script src="script.js"> tags, so the files wire
 * themselves up with no <base> rewriting. Assets are fetched and bundled at their
 * lesson-relative path (e.g. assets/space-cat.png), matching what the code refs.
 * JSZip is imported on demand so it's not in the initial bundle.
 */
export async function downloadZip(
  name: string,
  html: string,
  css: string,
  js: string,
  assets: AssetEntry[] = [],
): Promise<void> {
  const JSZip = (await import('jszip')).default
  const zip = new JSZip()

  zip.file('index.html', html)
  if (css.trim()) zip.file('styles.css', css)
  if (js.trim()) zip.file('script.js', js)

  // Fetch each asset and store it at its lesson-relative path. Skip any that
  // fail so one broken asset doesn't sink the whole download.
  await Promise.all(
    assets.map(async (a) => {
      try {
        const r = await fetch(a.url)
        if (!r.ok) return
        zip.file(a.path, await r.blob())
      } catch {
        /* skip unreachable asset */
      }
    }),
  )

  const blob = await zip.generateAsync({ type: 'blob' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = `${slugify(name)}.zip`
  document.body.appendChild(a)
  a.click()
  a.remove()
  setTimeout(() => URL.revokeObjectURL(url), 5000)
}
