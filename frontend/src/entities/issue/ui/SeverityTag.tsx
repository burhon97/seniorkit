import { severityLabel, type Severity } from '../model/finding'
import './issue.css'

export function SeverityTag({ severity }: { severity: Severity }) {
  return <span className={`sk-severity sk-severity--${severity}`}>{severityLabel[severity]}</span>
}
