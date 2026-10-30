import type { ReactNode } from 'react'

type Props = { caption: string; captionHidden?: boolean; children: ReactNode }

/** A data table. The caption is required: it names the table for screen readers. */
export function Table({ caption, captionHidden = false, children }: Props) {
  return (
    <div className="sk-table-wrap">
      <table className="sk-table">
        <caption className={captionHidden ? 'sk-visually-hidden' : undefined}>{caption}</caption>
        {children}
      </table>
    </div>
  )
}
