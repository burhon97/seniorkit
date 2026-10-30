type Props = { values: number[]; label: string; width?: number; height?: number }

/** A tiny trend line for 0–100 scores. The label carries the numbers for screen readers. */
export function Sparkline({ values, label, width = 80, height = 24 }: Props) {
  if (values.length < 2) {
    return <span className="sk-sparkline--empty" aria-label={label} role="img">—</span>
  }
  const pad = 2
  const step = (width - pad * 2) / (values.length - 1)
  const y = (v: number) => pad + (height - pad * 2) * (1 - Math.min(100, Math.max(0, v)) / 100)
  const points = values.map((v, i) => `${(pad + i * step).toFixed(1)},${y(v).toFixed(1)}`).join(' ')
  const last = values.at(-1) ?? 0
  const first = values[0] ?? 0
  const trend = last > first ? 'up' : last < first ? 'down' : 'flat'
  return (
    <svg className={`sk-sparkline sk-sparkline--${trend}`} width={width} height={height} viewBox={`0 0 ${String(width)} ${String(height)}`} role="img" aria-label={label}>
      <polyline points={points} fill="none" strokeWidth="2" strokeLinejoin="round" strokeLinecap="round" />
    </svg>
  )
}
