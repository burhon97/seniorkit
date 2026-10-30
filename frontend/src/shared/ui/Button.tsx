import type { ButtonHTMLAttributes } from 'react'
import { buttonClass, type ButtonVariant } from './buttonClass'

type Props = ButtonHTMLAttributes<HTMLButtonElement> & { variant?: ButtonVariant; busy?: boolean }

export function Button({ variant = 'primary', busy = false, className = '', type = 'button', disabled, children, ...rest }: Props) {
  return (
    <button {...rest} type={type} className={buttonClass(variant, className)} disabled={disabled === true || busy} aria-busy={busy || undefined}>
      {children}
    </button>
  )
}
