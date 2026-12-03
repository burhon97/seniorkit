import { Fragment, type ReactNode } from 'react'
import { Link } from 'react-router'
import { isSafeHref, parseMarkdown, type Inline } from '@/shared/lib'
import { CopyButton } from './CopyButton'

/**
 * Where a link in the source goes: `to` for a page of this site (a router
 * path, rendered as a client-side link), `href` for anything else. Return
 * null to render the link text without a link.
 */
export type ResolvedHref = { to: string } | { href: string } | null
export type HrefResolver = (href: string) => ResolvedHref

const defaultResolver: HrefResolver = (href) => (isSafeHref(href) ? { href } : null)

function inline(nodes: Inline[], resolve: HrefResolver): ReactNode {
  return nodes.map((n, i) => {
    switch (n.kind) {
      case 'code':
        return <code key={i}>{n.text}</code>
      case 'strong':
        return <strong key={i}>{n.text}</strong>
      case 'link': {
        const target = resolve(n.href)
        if (target && 'to' in target) {
          return (
            <Link key={i} to={target.to}>
              {n.text}
            </Link>
          )
        }
        // A resolver's href is checked again, so a bad resolver cannot emit a javascript: URL.
        if (!target || !isSafeHref(target.href)) return <Fragment key={i}>{n.text}</Fragment>
        const external = /^https?:/i.test(target.href)
        return (
          <a key={i} href={target.href} {...(external ? { rel: 'noopener noreferrer', target: '_blank' } : {})}>
            {n.text}
          </a>
        )
      }
      default:
        return <Fragment key={i}>{n.text}</Fragment>
    }
  })
}

type Props = { source: string; resolveHref?: HrefResolver }

/**
 * Renders our own Markdown docs as React elements. It never produces raw HTML:
 * HTML in the source shows up as text. Code blocks get a copy button.
 */
export function Markdown({ source, resolveHref = defaultResolver }: Props) {
  return (
    <div className="sk-prose">
      {parseMarkdown(source).map((b, i) => {
        switch (b.kind) {
          case 'heading': {
            const H = (['h1', 'h2', 'h3', 'h4'] as const)[b.level - 1] ?? 'h4'
            return (
              <H key={i} id={b.id}>
                {inline(b.content, resolveHref)}
              </H>
            )
          }
          case 'paragraph':
            return <p key={i}>{inline(b.content, resolveHref)}</p>
          case 'list': {
            const L = b.ordered ? 'ol' : 'ul'
            return (
              <L key={i} {...(b.ordered && b.start !== 1 ? { start: b.start } : {})}>
                {b.items.map((item, j) => (
                  <li key={j}>{inline(item, resolveHref)}</li>
                ))}
              </L>
            )
          }
          case 'table':
            return (
              // A wide table scrolls sideways; focus lets keyboard users scroll it.
              <div key={i} className="sk-table-wrap" tabIndex={0}>
                <table className="sk-table">
                  <thead>
                    <tr>
                      {b.head.map((cell, j) => (
                        <th key={j} scope="col">
                          {inline(cell, resolveHref)}
                        </th>
                      ))}
                    </tr>
                  </thead>
                  <tbody>
                    {b.rows.map((row, j) => (
                      <tr key={j}>
                        {row.map((cell, k) => (
                          <td key={k}>{inline(cell, resolveHref)}</td>
                        ))}
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )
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
