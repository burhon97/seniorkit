import { describe, expect, it } from 'vitest'
import { buildFixPrompt } from './prompt'

describe('buildFixPrompt', () => {
  it('names the check, location, and fix, and asks before editing', () => {
    const p = buildFixPrompt({
      checkId: 'ts.eval',
      category: 'security',
      severity: 'high',
      confidence: 1,
      file: 'src/run.ts',
      line: 7,
      message: 'eval on dynamic input',
      fix: 'Remove eval.',
    })
    expect(p).toContain('ts.eval (high, security) at src/run.ts:7')
    expect(p).toContain('Suggested fix: Remove eval.')
    expect(p).toMatch(/diff before applying/)
  })

  it('works for project-level findings without a file', () => {
    const p = buildFixPrompt({ checkId: 'ai.no-claude-md', category: 'ai_setup', severity: 'medium', confidence: 1, message: 'No CLAUDE.md', fix: 'Run seniorkit init.' })
    expect(p).toContain('flagged ai.no-claude-md (medium, ai_setup).')
    expect(p).toContain('Read the relevant code')
  })
})
