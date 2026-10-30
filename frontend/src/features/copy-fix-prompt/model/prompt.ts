import { findingLocation, type Finding } from '@/entities/issue'

/**
 * A prompt for an AI assistant to fix one finding. The report text is quoted as
 * data, and the assistant is asked to confirm before editing.
 */
export function buildFixPrompt(f: Finding): string {
  const where = findingLocation(f)
  return [
    `SeniorKit audit flagged ${f.checkId} (${f.severity}, ${f.category})${where ? ` at ${where}` : ''}.`,
    '',
    `Finding: ${f.message}`,
    `Suggested fix: ${f.fix}`,
    '',
    `Read ${where || 'the relevant code'}, confirm the issue is real, and fix it with the smallest safe change.`,
    'Show me the diff before applying it, then add or update a test that covers it.',
  ].join('\n')
}
