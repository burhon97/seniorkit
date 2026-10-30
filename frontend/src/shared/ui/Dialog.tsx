import { useEffect, useId, useRef, type KeyboardEvent, type ReactNode } from 'react'

type Props = {
  title: string
  description?: ReactNode
  onClose: () => void
  children?: ReactNode
  footer?: ReactNode
}

const focusable = 'a[href], button:not([disabled]), input:not([disabled]), select, textarea, [tabindex]:not([tabindex="-1"])'

/**
 * A modal dialog on the native <dialog> element: the browser makes the rest of
 * the page inert. Render it only while open. It focuses the first control,
 * keeps Tab inside, closes on Escape, and returns focus to whatever opened it.
 * (No library: Radix injects <style> tags, which our CSP blocks.)
 */
export function Dialog({ title, description, onClose, children, footer }: Props) {
  const ref = useRef<HTMLDialogElement>(null)
  const titleId = useId()
  const descId = useId()

  useEffect(() => {
    const dialog = ref.current
    if (!dialog) return
    const opener = document.activeElement instanceof HTMLElement ? document.activeElement : null
    if (typeof dialog.showModal === 'function') dialog.showModal()
    else dialog.setAttribute('open', '')
    const first = dialog.querySelector<HTMLElement>('[data-autofocus]') ?? dialog.querySelector<HTMLElement>(focusable)
    first?.focus()
    return () => {
      if (typeof dialog.close === 'function' && dialog.open) dialog.close()
      opener?.focus()
    }
  }, [])

  const onKeyDown = (e: KeyboardEvent<HTMLDialogElement>) => {
    if (e.key === 'Escape') {
      e.preventDefault()
      onClose()
      return
    }
    if (e.key !== 'Tab' || !ref.current) return
    const items = [...ref.current.querySelectorAll<HTMLElement>(focusable)]
    const first = items[0]
    const last = items.at(-1)
    if (e.shiftKey && document.activeElement === first) {
      e.preventDefault()
      last?.focus()
    } else if (!e.shiftKey && document.activeElement === last) {
      e.preventDefault()
      first?.focus()
    }
  }

  return (
    <dialog
      ref={ref}
      className="sk-dialog"
      aria-modal="true"
      aria-labelledby={titleId}
      aria-describedby={description ? descId : undefined}
      onKeyDown={onKeyDown}
      onCancel={(e) => {
        e.preventDefault()
        onClose()
      }}
    >
      <h2 id={titleId}>{title}</h2>
      {description && (
        <div id={descId} className="sk-dialog__description">
          {description}
        </div>
      )}
      {children}
      {footer && <div className="sk-dialog__footer">{footer}</div>}
    </dialog>
  )
}
