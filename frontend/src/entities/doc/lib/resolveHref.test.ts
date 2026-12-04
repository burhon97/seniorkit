import { describe, expect, it } from 'vitest'
import { joinRepoPath, resolveDocHref } from './resolveHref'

describe('resolveDocHref', () => {
  it('keeps links to docs the site shows on the site, with their anchor', () => {
    expect(resolveDocHref('docs/ci.md', 'checks.md')).toEqual({ to: '/docs/checks' })
    expect(resolveDocHref('README.md', 'docs/scoring.md#weights')).toEqual({ to: '/docs/scoring#weights' })
    expect(resolveDocHref('docs/quick-start.md', '../plugin/README.md')).toEqual({ to: '/docs/ai-commands' })
  })

  it('sends other repository files and folders to GitHub', () => {
    expect(resolveDocHref('docs/releasing.md', 'releasing.md#verifying-a-release')).toEqual({
      href: 'https://github.com/burhon97/senior-kit/blob/main/docs/releasing.md#verifying-a-release',
    })
    expect(resolveDocHref('docs/pack-authoring.md', '../packs/')).toEqual({
      href: 'https://github.com/burhon97/senior-kit/tree/main/packs/',
    })
    expect(resolveDocHref('plugin/README.md', 'TESTING.md')).toEqual({
      href: 'https://github.com/burhon97/senior-kit/blob/main/plugin/TESTING.md',
    })
  })

  it('keeps anchors and web links, and drops links that leave the repository or run script', () => {
    expect(resolveDocHref('docs/ci.md', '#github-actions')).toEqual({ href: '#github-actions' })
    expect(resolveDocHref('docs/ci.md', 'https://example.test')).toEqual({ href: 'https://example.test' })
    expect(resolveDocHref('docs/ci.md', '../../etc/passwd')).toBeNull()
    expect(resolveDocHref('docs/ci.md', 'javascript:alert(1)')).toBeNull()
  })
})

describe('joinRepoPath', () => {
  it('resolves . and ..', () => {
    expect(joinRepoPath('docs', './a/../b.md')).toBe('docs/b.md')
    expect(joinRepoPath('', 'x/')).toBe('x/')
    expect(joinRepoPath('', '..')).toBeNull()
  })
})
