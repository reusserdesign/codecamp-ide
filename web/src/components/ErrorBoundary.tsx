import { Component, type ErrorInfo, type ReactNode } from 'react'

/**
 * Catches render-time crashes so one bad lesson, pen, or share payload can't
 * white-screen the whole app. Shows a recoverable message with a reload instead
 * of an empty page.
 */
export class ErrorBoundary extends Component<
  { children: ReactNode },
  { error: Error | null }
> {
  state = { error: null as Error | null }

  static getDerivedStateFromError(error: Error) {
    return { error }
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    console.error('Render crash caught by ErrorBoundary:', error, info)
  }

  render() {
    if (this.state.error) {
      return (
        <div className="h-full grid place-items-center bg-neutral-950 text-neutral-300 p-6 text-center">
          <div className="max-w-md flex flex-col gap-3">
            <p className="text-sm">Something went wrong loading this view.</p>
            <p className="text-xs text-neutral-500 font-mono break-words">
              {this.state.error.message}
            </p>
            <button
              onClick={() => window.location.assign('/')}
              className="text-xs border border-neutral-700 px-3 py-1.5 rounded hover:bg-neutral-800 mx-auto"
            >
              Reload
            </button>
          </div>
        </div>
      )
    }
    return this.props.children
  }
}
