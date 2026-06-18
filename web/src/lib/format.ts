// Browser-side code formatting for the camper editor. Prettier's standalone
// build + parser plugins run entirely client-side (no server round-trip). This
// module is imported dynamically so Prettier only loads when a camper actually
// clicks "Format".
import * as prettier from 'prettier/standalone'
import type { Plugin } from 'prettier'
import htmlPlugin from 'prettier/plugins/html'
import postcssPlugin from 'prettier/plugins/postcss'
import babelPlugin from 'prettier/plugins/babel'
import estreePlugin from 'prettier/plugins/estree'

type Lang = 'html' | 'css' | 'js'

// Elements that never have a closing tag, so they shouldn't be expected on the
// tag stack.
const VOID_ELEMENTS = new Set([
  'area', 'base', 'br', 'col', 'embed', 'hr', 'img', 'input', 'link', 'meta',
  'param', 'source', 'track', 'wbr',
])

const HTML_TAG = /<!--[\s\S]*?-->|<!\[CDATA\[[\s\S]*?\]\]>|<!doctype[^>]*>|<(\/?)([a-zA-Z][\w-]*)([^>]*?)(\/?)>/gi

function lineColAt(source: string, index: number): { line: number; column: number } {
  let line = 1
  let column = 1
  for (let i = 0; i < index && i < source.length; i++) {
    if (source[i] === '\n') {
      line++
      column = 1
    } else {
      column++
    }
  }
  return { line, column }
}

/**
 * Heuristic HTML tag-balance check: flags unclosed tags and stray/mismatched
 * closing tags. Skips comments, doctype, and the contents of script/style.
 * Forgiving by design — it's meant to catch a forgotten </div>, not enforce a
 * full HTML spec.
 */
export function checkHtmlTags(source: string): SyntaxIssue | null {
  const stack: { name: string; index: number }[] = []
  let skipUntil: string | null = null
  let m: RegExpExecArray | null
  HTML_TAG.lastIndex = 0
  while ((m = HTML_TAG.exec(source))) {
    const full = m[0]
    if (full.startsWith('<!')) continue // comment / doctype / cdata
    const isClose = m[1] === '/'
    const name = m[2].toLowerCase()
    const selfClose = m[4] === '/'

    if (skipUntil) {
      if (isClose && name === skipUntil) skipUntil = null
      continue
    }
    if (isClose) {
      if (stack.length && stack[stack.length - 1].name === name) {
        stack.pop()
        continue
      }
      // Top doesn't match. If this tag opened deeper, an inner tag was left open.
      const open = [...stack].reverse().find((s) => s.name === name)
      if (open) {
        const top = stack[stack.length - 1]
        return { message: `Missing closing tag for <${top.name}>`, ...lineColAt(source, top.index) }
      }
      return { message: `Unexpected closing tag </${name}>`, ...lineColAt(source, m.index) }
    }
    if (name === 'script' || name === 'style') {
      if (!selfClose) skipUntil = name
      continue
    }
    if (!selfClose && !VOID_ELEMENTS.has(name)) {
      stack.push({ name, index: m.index })
    }
  }
  if (stack.length) {
    const top = stack[stack.length - 1]
    return { message: `Missing closing tag for <${top.name}>`, ...lineColAt(source, top.index) }
  }
  return null
}

const config: Record<Lang, { parser: string; plugins: Plugin[] }> = {
  html: { parser: 'html', plugins: [htmlPlugin] },
  css: { parser: 'css', plugins: [postcssPlugin] },
  js: { parser: 'babel', plugins: [babelPlugin, estreePlugin] },
}

/**
 * Pretty-print source for the given language. Throws on syntax errors (callers
 * should catch and leave the buffer untouched so a kid mid-typo isn't punished).
 */
export async function formatCode(lang: Lang, source: string): Promise<string> {
  const { parser, plugins } = config[lang]
  return prettier.format(source, {
    parser,
    plugins,
    tabWidth: 2,
    semi: true,
    singleQuote: false,
  })
}

export type SyntaxIssue = { message: string; line: number; column: number }

/**
 * Parse-check source via Prettier and report the first syntax error (1-based
 * line/column), or null if it's valid. Used to highlight broken code in the
 * editor. Note: the HTML parser is lenient, so it rarely flags markup; CSS/JS
 * are where real errors surface.
 */
export async function findSyntaxError(
  lang: Lang,
  source: string,
): Promise<SyntaxIssue | null> {
  if (!source.trim()) return null
  // Prettier's HTML parser is lenient and won't flag unclosed tags — the thing
  // campers trip on most — so HTML uses a dedicated tag-balance check.
  if (lang === 'html') return checkHtmlTags(source)
  try {
    await formatCode(lang, source) // formats too, but we only care that it parses
    return null
  } catch (e: unknown) {
    const err = e as { message?: string; loc?: { start?: { line?: number; column?: number } } }
    const start = err.loc?.start
    return {
      message: (err.message ?? 'Syntax error').split('\n')[0],
      line: start?.line ?? 1,
      column: start?.column ?? 1,
    }
  }
}
