// A deliberately small Markdown subset for content we ship (docs/quick-start.md):
// headings, paragraphs, fenced code, flat lists, `code`, **bold**, and links.
// It produces data, never HTML, so the renderer can only emit React text nodes.

export type Inline =
  | { kind: 'text'; text: string }
  | { kind: 'code'; text: string }
  | { kind: 'strong'; text: string }
  | { kind: 'link'; text: string; href: string }

export type Block =
  | { kind: 'heading'; level: 1 | 2 | 3; content: Inline[] }
  | { kind: 'paragraph'; content: Inline[] }
  | { kind: 'code'; lang: string; text: string }
  | { kind: 'list'; ordered: boolean; items: Inline[][] }

const inlineRe = /`([^`]+)`|\*\*([^*]+)\*\*|\[([^\]]+)\]\(([^)\s]+)\)/g

/** Only http(s), same-site absolute paths, and fragments become links. */
export function isSafeHref(href: string): boolean {
  return /^(https?:\/\/|\/(?!\/)|#)/i.test(href)
}

export function parseInline(src: string): Inline[] {
  const out: Inline[] = []
  let last = 0
  for (const m of src.matchAll(inlineRe)) {
    if (m.index > last) out.push({ kind: 'text', text: src.slice(last, m.index) })
    const [whole, code, strong, linkText, href] = m
    if (code !== undefined) out.push({ kind: 'code', text: code })
    else if (strong !== undefined) out.push({ kind: 'strong', text: strong })
    else if (linkText !== undefined && href !== undefined && isSafeHref(href)) {
      out.push({ kind: 'link', text: linkText, href })
    } else out.push({ kind: 'text', text: whole })
    last = m.index + whole.length
  }
  if (last < src.length) out.push({ kind: 'text', text: src.slice(last) })
  return out
}

export function parseMarkdown(src: string): Block[] {
  const lines = src.replace(/\r\n/g, '\n').split('\n')
  const blocks: Block[] = []
  let para: string[] = []
  const flush = () => {
    if (para.length > 0) blocks.push({ kind: 'paragraph', content: parseInline(para.join(' ')) })
    para = []
  }
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i] ?? ''
    const fence = /^```\s*([\w-]*)\s*$/.exec(line)
    if (fence) {
      flush()
      const body: string[] = []
      for (i++; i < lines.length && !/^```\s*$/.test(lines[i] ?? ''); i++) body.push(lines[i] ?? '')
      blocks.push({ kind: 'code', lang: fence[1] ?? '', text: body.join('\n') })
      continue
    }
    const heading = /^(#{1,3})\s+(.*)$/.exec(line)
    if (heading) {
      flush()
      const level = (heading[1]?.length ?? 1) as 1 | 2 | 3
      blocks.push({ kind: 'heading', level, content: parseInline(heading[2] ?? '') })
      continue
    }
    const item = /^\s*(?:([-*])|(\d+)\.)\s+(.*)$/.exec(line)
    if (item) {
      flush()
      const ordered = item[2] !== undefined
      const prev = blocks.at(-1)
      const content = parseInline(item[3] ?? '')
      if (prev?.kind === 'list' && prev.ordered === ordered) prev.items.push(content)
      else blocks.push({ kind: 'list', ordered, items: [content] })
      continue
    }
    if (line.trim() === '') flush()
    else para.push(line.trim())
  }
  flush()
  return blocks
}
