import type { ReactNode } from 'react'

type Props = { tone?: 'error' | 'info' | 'success'; title?: string; children: ReactNode }

export function Alert({ tone = 'info', title, children }: Props) {
  return (
    <div className={`sk-alert sk-alert--${tone}`} role={tone === 'error' ? 'alert' : 'status'}>
      {title && <p className="sk-alert__title">{title}</p>}
      <div>{children}</div>
    </div>
  )
}

export function Loading({ label = 'Loading…' }: { label?: string }) {
  return (
    <p className="sk-loading" role="status">
      {label}
    </p>
  )
}
