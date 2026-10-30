import { describe, expect, it } from 'vitest'
import { formatRelative } from './format'

describe('formatRelative', () => {
  const now = new Date('2026-10-30T12:00:00Z')
  it.each([
    ['2026-10-30T11:59:30Z', 'just now'],
    ['2026-10-30T09:00:00Z', '3 hours ago'],
    ['2026-10-29T12:00:00Z', 'yesterday'],
    ['not a date', ''],
  ])('%s → %s', (iso, want) => {
    expect(formatRelative(iso, now)).toBe(want)
  })
})
