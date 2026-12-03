import { Component, type ErrorInfo, type ReactNode } from 'react'
import { isRouteErrorResponse, Link, useRouteError } from 'react-router'

function Fallback({ notFound = false }: { notFound?: boolean }) {
  return (
    <main id="main" className="sk-page" role="alert">
      <h1>{notFound ? 'Page not found' : 'Something went wrong'}</h1>
      <p>{notFound ? 'That address does not exist.' : 'This page hit an unexpected error. Reload to try again.'}</p>
      <p>
        <a href={import.meta.env.BASE_URL}>Go to the home page</a>
      </p>
    </main>
  )
}

/** Route-level errors (render errors and failed lazy imports) inside the layout. */
export function RouteError() {
  const err = useRouteError()
  if (import.meta.env.DEV) console.error(err)
  if (isRouteErrorResponse(err) && err.status === 404) {
    return (
      <main id="main" className="sk-page">
        <h1>Page not found</h1>
        <p>
          <Link to="/">Go to the home page</Link>
        </p>
      </main>
    )
  }
  return <Fallback />
}

type State = { failed: boolean }

/** Last resort around the whole app. Error details stay in the console, never on screen. */
export class ErrorBoundary extends Component<{ children: ReactNode }, State> {
  override state: State = { failed: false }

  static getDerivedStateFromError(): State {
    return { failed: true }
  }

  override componentDidCatch(error: Error, info: ErrorInfo) {
    console.error(error, info.componentStack)
  }

  override render() {
    return this.state.failed ? <Fallback /> : this.props.children
  }
}
