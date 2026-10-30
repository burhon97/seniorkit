/** Score bands: 80+ is good, 50–79 fair, below 50 poor. */
export function scoreTone(score: number): 'good' | 'fair' | 'poor' {
  return score >= 80 ? 'good' : score >= 50 ? 'fair' : 'poor'
}
