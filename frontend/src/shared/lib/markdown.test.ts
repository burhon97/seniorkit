import { describe, expect, it } from 'vitest'
import { parseInline, parseMarkdown } from './markdown'

describe('parseMarkdown', () => {
  it('parses the blocks the docs use', () => {
    const blocks = parseMarkdown('# Title\n\nSome **bold** and `code`.\nSame paragraph.\n\n```sh\nseniorkit init\n```\n\n- one\n- two\n\n1. first\n')
    expect(blocks.map((b) => b.kind)).toEqual(['heading', 'paragraph', 'code', 'list', 'list'])
    expect(blocks[2]).toEqual({ kind: 'code', lang: 'sh', text: 'seniorkit init' })
    expect(blocks[1]).toEqual({
      kind: 'paragraph',
      content: [
        { kind: 'text', text: 'Some ' },
        { kind: 'strong', text: 'bold' },
        { kind: 'text', text: ' and ' },
        { kind: 'code', text: 'code' },
        { kind: 'text', text: '. Same paragraph.' },
      ],
    })
  })

  it('keeps raw HTML as text', () => {
    expect(parseInline('<img src=x onerror=alert(1)>')).toEqual([{ kind: 'text', text: '<img src=x onerror=alert(1)>' }])
  })

  it('refuses script and protocol-relative links', () => {
    for (const href of ['javascript:alert(1)', 'JAVASCRIPT:alert(1)', 'data:text/html,x', '//evil.test']) {
      const nodes = parseInline(`[x](${href})`)
      expect(nodes.every((n) => n.kind === 'text')).toBe(true)
      expect(nodes.map((n) => n.text).join('')).toBe(`[x](${href})`)
    }
    expect(parseInline('[docs](https://example.test)')[0]).toEqual({ kind: 'link', text: 'docs', href: 'https://example.test' })
  })
})
