// Port of internal/uitext/description.go (CleanDescriptionSummary,
// ParseStructuredDescription, StripMarkdownLinks) and buildInlineSpans from
// cmd/gateway-desktop/internal/theme/description.go.

const descFenceRe = /```[\s\S]*?```/g
const descLinkRe = /\[([^\]]+)\]\([^)]+\)/g
const descNumberedRe = /^\d+[.)]\s+/
const descInlineTailRe =
  /(?:^|\s+)(args|arguments|parameters|params|returns|return|examples?|参数|参数说明|输入参数|返回值?)\s*[:：].*$/i
const descParamLineRe = /^[-*•+]?\s*`?([A-Za-z0-9_.-]+)`?(?:\s*\(([^)]*)\))?\s*[:：-]\s*(.+)$/
const descSpaceRe = /\s+/g

export interface ParamDoc {
  name: string
  type: string
  desc: string
}

export interface StructuredDescription {
  lead: string
  paragraphs: string[]
  bullets: string[]
  params: ParamDoc[]
  hasMoreRaw: boolean
}

export type Span = { text: string; kind: 'plain' | 'code' | 'bold' }

function trimSet(s: string, cutset: string, left = true, right = true): string {
  let a = 0
  let b = s.length
  if (left) while (a < b && cutset.includes(s[a])) a++
  if (right) while (b > a && cutset.includes(s[b - 1])) b--
  return s.slice(a, b)
}

const paramPrefixes = [
  'args:', 'args：', 'arguments:', 'arguments：', 'parameters:', 'parameters：',
  'params:', 'params：', 'inputs:', 'inputs：', 'input:', 'input：',
  '参数:', '参数：', '参数说明:', '参数说明：', '输入参数:', '输入参数：',
]
const otherPrefixes = [
  'returns:', 'returns：', 'return:', 'return：', 'outputs:', 'outputs：',
  'output:', 'output：', 'example:', 'example：', 'examples:', 'examples：',
  'usage:', 'usage：', 'raises:', 'raises：', '返回:', '返回：', '返回值:', '返回值：',
  '示例:', '示例：',
]

function isDescSectionHeader(line: string): { kind: '' | 'params' | 'meta'; rest: string } {
  let trimmed = trimSet(line, '#*>- ', true, false).trim()
  trimmed = trimSet(trimmed, '*_')
  const lower = trimmed.toLowerCase()
  for (const p of paramPrefixes) {
    if (lower.startsWith(p)) return { kind: 'params', rest: trimmed.slice(p.length).trim() }
  }
  for (const p of otherPrefixes) {
    if (lower.startsWith(p)) return { kind: 'meta', rest: trimmed.slice(p.length).trim() }
  }
  return { kind: '', rest: '' }
}

export function stripMarkdownLinks(s: string): string {
  return s.replace(descLinkRe, '$1')
}

function stripInlineMarkdown(s: string): string {
  s = stripMarkdownLinks(s)
  s = s.split('**').join('').split('__').join('').split('`').join('')
  return s.replace(descSpaceRe, ' ').trim()
}

function isIdentifierOnlyHeading(s: string): boolean {
  if (s === '' || /[ \t]/.test(s)) return false
  for (const ch of s) {
    if (ch.charCodeAt(0) > 127) return false
    if (!(/[\p{L}\p{Nd}]/u.test(ch) || '_-./'.includes(ch))) return false
  }
  return true
}

function extractFirstSentence(text: string, maxRunes: number): string {
  const runes = Array.from(text.trim())
  if (runes.length === 0) return ''
  for (let i = 0; i < runes.length; i++) {
    const r = runes[i]
    if (r === '。' || r === '！' || r === '？' || r === '；') {
      if (i >= 5) {
        if (r === '；') return runes.slice(0, i).join('').trim()
        return runes.slice(0, i + 1).join('').trim()
      }
    }
    if ((r === '.' || r === '!' || r === '?') && i >= 6) {
      if (i + 1 === runes.length) return runes.slice(0, i + 1).join('').trim()
      if (/\s/.test(runes[i + 1])) {
        if (/\p{Nd}/u.test(runes[i - 1])) continue
        const tailLower = runes.slice(Math.max(0, i - 3), i + 1).join('').toLowerCase()
        if (tailLower.endsWith('e.g.') || tailLower.endsWith('i.e.')) continue
        return runes.slice(0, i + 1).join('').trim()
      }
    }
  }
  if (maxRunes > 0 && runes.length > maxRunes) return runes.slice(0, maxRunes).join('').trim() + '…'
  return runes.join('').trim()
}

function normalize(raw: string): string {
  return raw.replace(/\r\n/g, '\n').replace(/\r/g, '\n').trim()
}

/** One-sentence core summary for 1-2 line list rows. */
export function cleanDescriptionSummary(raw: string): string {
  let norm = normalize(raw)
  if (norm === '') return ''
  norm = norm.replace(descFenceRe, '\n')
  const lines = norm.split('\n')
  const paraParts: string[] = []

  outer: for (let idx = 0; idx < lines.length; idx++) {
    const line = lines[idx].trim()
    if (line === '' || line === '---' || line === '===' || line === '***') {
      if (paraParts.length > 0) break
      continue
    }
    if (isDescSectionHeader(line).kind !== '') break

    const isHeading = line.startsWith('#')
    let cleaned = trimSet(line, '#>', true, false).trim()
    if (isHeading && isIdentifierOnlyHeading(cleaned) && idx + 1 < lines.length) continue

    for (const prefix of ['- ', '* ', '+ ', '• ']) {
      if (cleaned.startsWith(prefix)) {
        if (paraParts.length > 0) break outer
        cleaned = cleaned.slice(prefix.length).trim()
        break
      }
    }
    const num = descNumberedRe.exec(cleaned)
    if (num) {
      if (paraParts.length > 0) break
      cleaned = cleaned.slice(num[0].length).trim()
    }

    cleaned = cleaned.replace(descInlineTailRe, '')
    cleaned = stripInlineMarkdown(cleaned)
    if (cleaned !== '') {
      paraParts.push(cleaned)
      if (isHeading) break
    }
  }
  let joined = paraParts.join(' ')
  joined = joined.replace(descInlineTailRe, '')
  joined = stripInlineMarkdown(joined)
  return extractFirstSentence(joined, 140)
}

function parseDescParamLine(line: string): ParamDoc | null {
  const m = descParamLineRe.exec(line)
  if (!m) return null
  return { name: m[1], type: (m[2] ?? '').trim(), desc: stripInlineMarkdown(m[3]) }
}

function parseDescBulletLine(trimmed: string): string | null {
  for (const pfx of ['- ', '* ', '+ ', '• ']) {
    if (trimmed.startsWith(pfx)) return trimmed.slice(pfx.length).trim()
  }
  const num = descNumberedRe.exec(trimmed)
  if (num) return trimmed.slice(num[0].length).trim()
  return null
}

/** Splits a raw description into lead prose, bullets, and parameter blocks. */
export function parseStructuredDescription(raw: string): StructuredDescription {
  const out: StructuredDescription = { lead: '', paragraphs: [], bullets: [], params: [], hasMoreRaw: false }
  const norm = normalize(raw)
  if (norm === '') return out

  const hasCodeFence = norm.includes('```')
  const lines = norm.replace(descFenceRe, '\n').split('\n')
  let mode: 'prose' | 'params' | 'meta' = 'prose'
  let curPara: string[] = []

  const flushPara = () => {
    if (curPara.length === 0) return
    const para = curPara.join(' ').trim()
    curPara = []
    if (para === '') return
    if (out.lead === '') out.lead = para
    else out.paragraphs.push(para)
  }

  const handleParamsLine = (rawLine: string, trimmed: string): boolean => {
    const item = parseDescParamLine(trimmed)
    if (item) {
      out.params.push(item)
      return true
    }
    const indented = rawLine.startsWith('  ') || rawLine.startsWith('\t')
    if (indented && out.params.length > 0) {
      const last = out.params[out.params.length - 1]
      last.desc = (last.desc + ' ' + stripInlineMarkdown(trimmed)).trim()
      return true
    }
    mode = 'prose'
    return false
  }

  const handleProseLine = (trimmed: string, idx: number) => {
    if (trimmed.startsWith('#')) {
      flushPara()
      const h = trimSet(trimmed, '#', true, false).trim()
      if (isIdentifierOnlyHeading(h) && idx + 1 < lines.length) return
      if (h !== '') {
        curPara.push(h)
        flushPara()
      }
      return
    }
    const bullet = parseDescBulletLine(trimmed)
    if (bullet !== null) {
      flushPara()
      if (bullet !== '') out.bullets.push(bullet)
      return
    }
    const tail = descInlineTailRe.exec(trimmed)
    if (tail && tail.index > 0) {
      const head = trimmed.slice(0, tail.index).trim()
      if (head !== '') curPara.push(head)
      flushPara()
      if (isDescSectionHeader(trimmed.slice(tail.index).trim()).rest !== '') out.hasMoreRaw = true
      return
    }
    curPara.push(stripMarkdownLinks(trimmed))
  }

  lines.forEach((rawLine, idx) => {
    const trimmed = rawLine.trim()
    if (trimmed === '' || trimmed === '---' || trimmed === '===') {
      flushPara()
      return
    }
    const sec = isDescSectionHeader(trimmed)
    if (sec.kind !== '') {
      flushPara()
      mode = sec.kind
      if (sec.rest !== '') {
        if (sec.kind === 'params') {
          const item = parseDescParamLine(sec.rest)
          if (item) out.params.push(item)
        } else {
          out.bullets.push(sec.rest)
        }
      }
      return
    }
    if (mode === 'params' && handleParamsLine(rawLine, trimmed)) return
    if (mode === 'meta') {
      const item = trimSet(trimmed, '-*•+ ', true, false).trim()
      if (item !== '') out.bullets.push(item)
      return
    }
    handleProseLine(trimmed, idx)
  })
  flushPara()

  if (out.lead === '' && out.bullets.length > 0) {
    out.lead = out.bullets[0]
    out.bullets = out.bullets.slice(1)
  }
  if (
    hasCodeFence ||
    out.paragraphs.length > 1 ||
    out.bullets.length > 5 ||
    out.params.length > 0 ||
    (norm.includes('\n') && Array.from(norm).length > Array.from(out.lead).length + 20)
  ) {
    out.hasMoreRaw = true
  }
  return out
}

/** Inline `code` and **bold** markers to spans (buildInlineSpans). */
export function inlineSpans(input: string): Span[] {
  const spans: Span[] = []
  let rem = stripMarkdownLinks(input)
  while (rem.length > 0) {
    const tick = rem.indexOf('`')
    const bold = rem.indexOf('**')
    if (tick === -1 && bold === -1) {
      spans.push({ text: rem, kind: 'plain' })
      break
    }
    if (tick !== -1 && (bold === -1 || tick < bold)) {
      const end = rem.indexOf('`', tick + 1) - (tick + 1)
      if (end > 0) {
        if (tick > 0) spans.push({ text: rem.slice(0, tick), kind: 'plain' })
        spans.push({ text: rem.slice(tick + 1, tick + 1 + end), kind: 'code' })
        rem = rem.slice(tick + 1 + end + 1)
        continue
      }
    }
    if (bold !== -1) {
      const end = rem.indexOf('**', bold + 2) - (bold + 2)
      if (end > 0) {
        if (bold > 0) spans.push({ text: rem.slice(0, bold), kind: 'plain' })
        spans.push({ text: rem.slice(bold + 2, bold + 2 + end), kind: 'bold' })
        rem = rem.slice(bold + 2 + end + 2)
        continue
      }
    }
    spans.push({ text: rem, kind: 'plain' })
    break
  }
  return spans
}
