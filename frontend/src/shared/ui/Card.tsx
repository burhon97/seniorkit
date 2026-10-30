import { useId, type ReactNode } from 'react'

type Props = { title?: string; actions?: ReactNode; children: ReactNode; className?: string }

/** A titled section; the title labels the region for screen readers. */
export function Card({ title, actions, children, className = '' }: Props) {
  const id = useId()
  return (
    <section className={`sk-card ${className}`.trim()} aria-labelledby={title ? id : undefined}>
      {(title ?? actions) && (
        <header className="sk-card__header">
          {title && <h2 id={id}>{title}</h2>}
          {actions}
        </header>
      )}
      {children}
    </section>
  )
}
