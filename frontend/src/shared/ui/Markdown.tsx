import { Fragment, type ReactNode } from 'react'
import { parseMarkdown, type Inline } from '@/shared/lib'
import { CopyButton } from './CopyButton'

function inline(nodes: Inline[]): ReactNode {
  return nodes.map((n, i) => {
    switch (n.kind) {
      case 'code':
        return <code key={i}>{n.text}</code>
      case 'strong':
        return <strong key={i}>{n.text}</strong>
      case 'link': {
        const external = /^https?:/i.test(n.href)
        return (
          <a key={i} href={n.href} {...(external ? { rel: 'noopener noreferrer', target: '_blank' } : {})}>
            {n.text}
          </a>
        )
      }
      default:
        return <Fragment key={i}>{n.text}</Fragment>
    }
  })
}

/**
 * Renders our own Markdown docs as React elements. It never produces raw HTML:
 * HTML in the source shows up as text. Shell code blocks get a copy button.
 */
export function Markdown({ source }: { source: string }) {
  return (
    <div className="sk-prose">
      {parseMarkdown(source).map((b, i) => {
        switch (b.kind) {
          case 'heading': {
            const H = b.level === 1 ? 'h1' : b.level === 2 ? 'h2' : 'h3'
            return <H key={i}>{inline(b.content)}</H>
          }
          case 'paragraph':
            return <p key={i}>{inline(b.content)}</p>
          case 'list': {
            const L = b.ordered ? 'ol' : 'ul'
            return (
              <L key={i}>
                {b.items.map((item, j) => (
                  <li key={j}>{inline(item)}</li>
                ))}
              </L>
            )
          }
          case 'code':
            return (
              <div key={i} className="sk-codeblock">
                {/* A long line scrolls sideways; focus lets keyboard users scroll it (axe scrollable-region-focusable). */}
                <pre tabIndex={0}>
                  <code>{b.text}</code>
                </pre>
                <CopyButton text={b.text} label="Copy" />
              </div>
            )
        }
      })}
    </div>
  )
}
