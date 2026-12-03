import { describe, expect, it } from 'vitest'
import { parseInline, parseMarkdown, slugify, splitRow } from './markdown'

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

  it('keeps relative links for the renderer to resolve', () => {
    expect(parseInline('[ci](ci.md#x)')[0]).toEqual({ kind: 'link', text: 'ci', href: 'ci.md#x' })
    expect(parseInline('[up](../packs/)')[0]).toEqual({ kind: 'link', text: 'up', href: '../packs/' })
  })

  it('parses tables, escaped pipes, and pipes inside code', () => {
    const [table] = parseMarkdown('| A | B |\n|---|:-:|\n| `x | y` | a \\| b |\n| 1 | 2 |\n\nafter')
    expect(table?.kind).toBe('table')
    if (table?.kind !== 'table') return
    expect(table.rows).toHaveLength(2)
    expect(table.rows[0]?.[0]).toEqual([{ kind: 'code', text: 'x | y' }])
    expect(table.rows[0]?.[1]).toEqual([{ kind: 'text', text: 'a | b' }])
    expect(splitRow('|a|b|')).toEqual(['a', 'b'])
  })

  it('joins wrapped list items and reads code fenced inside a list', () => {
    const blocks = parseMarkdown('1. Install the CLI: `a` or\n   `b`.\n2. Then:\n\n   ```text\n   /plugin x\n   /plugin y\n   ```\n3. Done')
    expect(blocks.map((b) => b.kind)).toEqual(['list', 'code', 'list'])
    expect(blocks[0]).toMatchObject({ start: 1, items: [[{ text: 'Install the CLI: ' }, { text: 'a' }, { text: ' or ' }, { text: 'b' }, { text: '.' }], [{ text: 'Then:' }]] })
    expect(blocks[1]).toEqual({ kind: 'code', lang: 'text', text: '/plugin x\n/plugin y' })
    expect(blocks[2]).toMatchObject({ ordered: true, start: 3 })
  })

  it('gives headings unique GitHub-style ids and drops HTML comments', () => {
    const blocks = parseMarkdown('<!-- Generated. Do not edit. -->\n# `seniorkit init`\n## Setup\n## Setup\n#### Deep')
    expect(blocks.map((b) => (b.kind === 'heading' ? b.id : b.kind))).toEqual(['seniorkit-init', 'setup', 'setup-1', 'deep'])
    expect(slugify('Verifying a release!')).toBe('verifying-a-release')
  })
})
