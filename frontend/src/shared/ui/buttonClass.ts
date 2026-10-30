export type ButtonVariant = 'primary' | 'secondary' | 'danger' | 'ghost'

/** Class names for button-styled elements, so links can look like buttons. */
export function buttonClass(variant: ButtonVariant = 'primary', extra = ''): string {
  return `sk-button sk-button--${variant} ${extra}`.trim()
}
