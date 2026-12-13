import { Component, type ReactNode } from 'react'
import { ui } from '../i18n'

interface Props {
  /** The page drawn: a new one draws again instead of the fallback. */
  resetKey?: string
  /** What the fallback is drawn in: a page's frame, inside the shell. */
  frame?: (fallback: ReactNode) => ReactNode
  children: ReactNode
}

interface State {
  failed: boolean
  key?: string
}

/** What a page shows when drawing it throws (issue #217): one bad value
 * must not blank the whole interface. Around the routed pages, so the
 * sidebar and the phone bar stay, and around the whole app as a last
 * resort. */
export class ErrorBoundary extends Component<Props, State> {
  state: State = { failed: false, key: this.props.resetKey }

  static getDerivedStateFromError(): Partial<State> {
    return { failed: true }
  }

  static getDerivedStateFromProps(props: Props, state: State): Partial<State> | null {
    return props.resetKey !== state.key ? { failed: false, key: props.resetKey } : null
  }

  render() {
    if (!this.state.failed) return this.props.children
    const fallback = (
      <div className="card empty" role="alert">
        <p>{ui.errors.fallback}</p>
        <button type="button" className="btn" onClick={() => window.location.reload()}>
          {ui.actions.reload}
        </button>
      </div>
    )
    return this.props.frame ? this.props.frame(fallback) : fallback
  }
}
