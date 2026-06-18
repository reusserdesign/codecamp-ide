import CodeMirror from '@uiw/react-codemirror'
import { html } from '@codemirror/lang-html'
import { css } from '@codemirror/lang-css'
import { javascript } from '@codemirror/lang-javascript'
import { linter, lintGutter, type Diagnostic } from '@codemirror/lint'
import type { EditorView } from '@codemirror/view'
import { useTheme } from '../lib/theme'

type Lang = 'html' | 'css' | 'js'

// Highlight broken syntax: parse the doc with Prettier (lazy-loaded, shared with
// the Format feature) and mark the error location. Debounced by CodeMirror so it
// doesn't run on every keystroke.
function syntaxLinter(lang: Lang) {
  return linter(async (view: EditorView): Promise<Diagnostic[]> => {
    const doc = view.state.doc
    const { findSyntaxError } = await import('../lib/format')
    const issue = await findSyntaxError(lang, doc.toString())
    if (!issue) return []
    const lineNo = Math.min(Math.max(issue.line, 1), doc.lines)
    const line = doc.line(lineNo)
    const from = Math.min(line.from + Math.max(issue.column - 1, 0), line.to)
    return [
      {
        from,
        to: Math.min(from + 1, doc.length),
        severity: 'error',
        message: issue.message,
      },
    ]
  })
}

const langExtensions = {
  html: () => [html()],
  css: () => [css()],
  js: () => [javascript()],
}

function extensionsFor(lang: Lang) {
  return [...langExtensions[lang](), lintGutter(), syntaxLinter(lang)]
}

export function Editor({
  lang,
  value,
  onChange,
}: {
  lang: Lang
  value: string
  onChange: (v: string) => void
}) {
  const [theme] = useTheme()
  return (
    <CodeMirror
      value={value}
      height="100%"
      theme={theme === 'light' ? 'light' : 'dark'}
      extensions={extensionsFor(lang)}
      onChange={onChange}
      basicSetup={{
        lineNumbers: true,
        highlightActiveLine: true,
        bracketMatching: true,
        closeBrackets: true,
        autocompletion: true,
      }}
      style={{ height: '100%', fontSize: '14px' }}
    />
  )
}
