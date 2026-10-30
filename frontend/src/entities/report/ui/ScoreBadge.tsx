import { scoreTone } from '../model/score'
import './report.css'

type Props = { score: number | undefined; size?: 'sm' | 'lg'; label?: string }

/** A 0–100 score, colored by band and readable without color. */
export function ScoreBadge({ score, size = 'sm', label = 'Score' }: Props) {
  if (score === undefined) {
    return <span className="sk-score sk-score--none">No score yet</span>
  }
  return (
    <span className={`sk-score sk-score--${scoreTone(score)} sk-score--${size}`} aria-label={`${label}: ${String(score)} out of 100`}>
      {score}
    </span>
  )
}
