// A deliberately small Markdown subset for the docs we ship (docs/*.md):
// headings, paragraphs, fenced code (also indented in a list item), flat lists
// whose items may wrap onto indented lines, tables, `code`, **bold**, and links. It produces data, never HTML, so the renderer can only emit React text
// nodes. HTML comments are dropped; any other HTML stays visible as text.

export type Inline =
  | { kind: 'text'; text: string }
  | { kind: 'code'; text: string }
  | { kind: 'strong'; text: string }
  | { kind: 'link'; text: string; href: string }

export type HeadingLevel = 1 | 2 | 3 | 4

export type Block =
  | { kind: 'heading'; level: HeadingLevel; id: string; content: Inline[] }
  | { kind: 'paragraph'; content: Inline[] }
  | { kind: 'code'; lang: string; text: string }
  | { kind: 'list'; ordered: boolean; start: number; items: Inline[][] }
  | { kind: 'table'; head: Inline[][]; rows: Inline[][][] }

const inlineRe = /`([^`]+)`|\*\*([^*]+)\*\*|\[([^\]]+)\]\(([^)\s]+)\)/g

/** Only http(s), same-site absolute paths, and fragments become links. */
export function isSafeHref(href: string): boolean {
  return /^(https?:\/\/|\/(?!\/)|#)/i.test(href)
}

/** A link to another file in the repository, such as `ci.md` or `../packs/`. */
export function isRelativeHref(href: string): boolean {
  return /^(\.{1,2}\/|[\w-])/.test(href) && !/^[a-z][a-z0-9+.-]*:/i.test(href)
}

/** GitHub's heading anchors: lowercase, punctuation dropped, spaces to hyphens. */
export function slugify(text: string): string {
  return text
    .toLowerCase()
    .replace(/[^\p{L}\p{N}\s_-]/gu, '')
    .trim()
    .replace(/\s/g, '-')
}

export function parseInline(src: string): Inline[] {
  const out: Inline[] = []
  let last = 0
  for (const m of src.matchAll(inlineRe)) {
    if (m.index > last) out.push({ kind: 'text', text: src.slice(last, m.index) })
    const [whole, code, strong, linkText, href] = m
    if (code !== undefined) out.push({ kind: 'code', text: code })
    else if (strong !== undefined) out.push({ kind: 'strong', text: strong })
    else if (linkText !== undefined && href !== undefined && (isSafeHref(href) || isRelativeHref(href))) {
      out.push({ kind: 'link', text: linkText, href })
    } else out.push({ kind: 'text', text: whole })
    last = m.index + whole.length
  }
  if (last < src.length) out.push({ kind: 'text', text: src.slice(last) })
  return out
}

function plainText(nodes: Inline[]): string {
  return nodes.map((n) => n.text).join('')
}

/** Splits a table row on `|`, except an escaped `\|` or one inside backticks. */
export function splitRow(line: string): string[] {
  const cells: string[] = []
  let cell = ''
  let inCode = false
  const body = line.trim().replace(/^\|/, '').replace(/\|$/, '')
  for (let i = 0; i < body.length; i++) {
    const ch = body.charAt(i)
    if (ch === '\\' && body[i + 1] === '|') {
      cell += '|'
      i++
    } else if (ch === '`') {
      inCode = !inCode
      cell += ch
    } else if (ch === '|' && !inCode) {
      cells.push(cell.trim())
      cell = ''
    } else cell += ch
  }
  cells.push(cell.trim())
  return cells
}

const tableSeparator = /^\s*\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)*\|?\s*$/

export function parseMarkdown(src: string): Block[] {
  const lines = src
    .replace(/\r\n/g, '\n')
    .replace(/<!--[\s\S]*?-->/g, '')
    .split('\n')
  const blocks: Block[] = []
  const usedIds = new Map<string, number>()
  let para: string[] = []
  // The list item that an indented line right below it continues.
  let openItem: { items: Inline[][]; raw: string } | null = null
  const flush = () => {
    if (para.length > 0) blocks.push({ kind: 'paragraph', content: parseInline(para.join(' ')) })
    para = []
    openItem = null
  }
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i] ?? ''
    const fence = /^(\s*)```\s*([\w-]*)\s*$/.exec(line)
    if (fence) {
      flush()
      // A fence indented under a list item: drop that indent from its lines.
      const indent = fence[1] ?? ''
      const body: string[] = []
      for (i++; i < lines.length && !/^\s*```\s*$/.test(lines[i] ?? ''); i++) {
        const l = lines[i] ?? ''
        body.push(l.startsWith(indent) ? l.slice(indent.length) : l.trimStart())
      }
      blocks.push({ kind: 'code', lang: fence[2] ?? '', text: body.join('\n') })
      continue
    }
    const heading = /^(#{1,4})\s+(.*)$/.exec(line)
    if (heading) {
      flush()
      const level = (heading[1]?.length ?? 1) as HeadingLevel
      const content = parseInline(heading[2] ?? '')
      // Repeated headings get -1, -2, ... like GitHub, so every anchor is unique.
      const base = slugify(plainText(content))
      const seen = usedIds.get(base) ?? 0
      usedIds.set(base, seen + 1)
      blocks.push({ kind: 'heading', level, id: seen === 0 ? base : `${base}-${String(seen)}`, content })
      continue
    }
    if (line.trimStart().startsWith('|') && tableSeparator.test(lines[i + 1] ?? '')) {
      flush()
      const head = splitRow(line).map(parseInline)
      const rows: Inline[][][] = []
      for (i += 2; i < lines.length && (lines[i] ?? '').trimStart().startsWith('|'); i++) {
        rows.push(splitRow(lines[i] ?? '').map(parseInline))
      }
      i--
      blocks.push({ kind: 'table', head, rows })
      continue
    }
    const item = /^\s*(?:([-*])|(\d+)\.)\s+(.*)$/.exec(line)
    if (item) {
      flush()
      const ordered = item[2] !== undefined
      const prev = blocks.at(-1)
      const raw = item[3] ?? ''
      let list: Extract<Block, { kind: 'list' }>
      if (prev?.kind === 'list' && prev.ordered === ordered) list = prev
      else {
        // A list split by a code block keeps counting: "2." starts at 2.
        list = { kind: 'list', ordered, start: ordered ? Number(item[2]) : 1, items: [] }
        blocks.push(list)
      }
      list.items.push(parseInline(raw))
      openItem = { items: list.items, raw }
      continue
    }
    if (openItem && /^\s+\S/.test(line)) {
      openItem.raw += ` ${line.trim()}`
      openItem.items[openItem.items.length - 1] = parseInline(openItem.raw)
      continue
    }
    if (line.trim() === '') flush()
    else {
      openItem = null
      para.push(line.trimStart().startsWith('>') ? line.trimStart().replace(/^>\s?/, '') : line.trim())
    }
  }
  flush()
  return blocks
}
