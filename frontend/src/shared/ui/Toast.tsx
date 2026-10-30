import { useCallback, useMemo, useRef, useState, type ReactNode } from 'react'
import { ToastContext, type ToastTone } from './useToast'

type Toast = { id: number; message: string; tone: ToastTone }

/** Announces short messages in a polite live region; each disappears after 5 s. */
export function ToastProvider({ children }: { children: ReactNode }) {
  const [toasts, setToasts] = useState<Toast[]>([])
  const next = useRef(0)
  const dismiss = useCallback((id: number) => {
    setToasts((t) => t.filter((x) => x.id !== id))
  }, [])
  const show = useCallback(
    (message: string, tone: ToastTone = 'info') => {
      const id = ++next.current
      setToasts((t) => [...t, { id, message, tone }])
      setTimeout(() => {
        dismiss(id)
      }, 5000)
    },
    [dismiss],
  )
  const api = useMemo(() => ({ show }), [show])
  return (
    <ToastContext value={api}>
      {children}
      <div className="sk-toasts" role="status" aria-live="polite">
        {toasts.map((t) => (
          <div key={t.id} className={`sk-toast sk-toast--${t.tone}`}>
            <span>{t.message}</span>
            <button
              type="button"
              className="sk-toast__close"
              aria-label="Dismiss notification"
              onClick={() => {
                dismiss(t.id)
              }}
            >
              ×
            </button>
          </div>
        ))}
      </div>
    </ToastContext>
  )
}
