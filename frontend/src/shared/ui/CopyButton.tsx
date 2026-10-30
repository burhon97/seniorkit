import { useEffect, useState } from 'react'
import { buttonClass } from './buttonClass'

type Props = { text: string; label?: string; className?: string }

/** Copies text to the clipboard and says so, visibly and to screen readers. */
export function CopyButton({ text, label = 'Copy', className = '' }: Props) {
  const [state, setState] = useState<'idle' | 'copied' | 'failed'>('idle')
  useEffect(() => {
    if (state === 'idle') return
    const t = setTimeout(() => {
      setState('idle')
    }, 2000)
    return () => {
      clearTimeout(t)
    }
  }, [state])
  const copy = () => {
    navigator.clipboard.writeText(text).then(
      () => {
        setState('copied')
      },
      () => {
        setState('failed')
      },
    )
  }
  return (
    <button type="button" className={buttonClass('secondary', `sk-copy ${className}`)} onClick={copy}>
      {state === 'copied' ? 'Copied' : state === 'failed' ? 'Copy failed' : label}
      <span className="sk-visually-hidden" aria-live="polite">
        {state === 'copied' ? 'Copied to clipboard' : state === 'failed' ? 'Could not copy; select the text instead' : ''}
      </span>
    </button>
  )
}
