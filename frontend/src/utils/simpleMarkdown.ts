/**
 * 极简零依赖 GFM Markdown 渲染器（用于展示只读 AI 提示词、诊断报告与问题解读）
 *
 * 先对全部输入做 HTML 实体转义以阻断 XSS，再还原标题、表格（含对齐）、任务复选框列表、
 * 嵌套列表、引用块、分割线、围栏代码块与行内样式，避免引入重型 markdown 依赖膨胀单二进制体积
 */
export function renderSimpleMarkdown(raw: string, depth = 0): string {
  if (!raw) return ''
  const normalized = raw.replace(/\r\n/g, '\n')
  const blocks: string[] = []
  const lines = normalized.split('\n')

  let i = 0
  while (i < lines.length) {
    const line = lines[i]
    const trimmed = line.trim()

    if (trimmed === '') {
      i++
      continue
    }

    // 围栏代码块（按起始围栏字符与长度配对闭合，支持 4 反引号包裹 3 反引号及 markdown 嵌套预览）
    const fenceOpen = matchFenceOpen(line)
    if (fenceOpen) {
      const codeLines: string[] = []
      i++
      while (i < lines.length && !isFenceClose(lines[i], fenceOpen.char, fenceOpen.len)) {
        codeLines.push(lines[i])
        i++
      }
      if (i < lines.length) i++
      const body = codeLines.join('\n')
      if (depth < 2 && isMarkdownFence(fenceOpen.lang, body)) {
        blocks.push(
          `<div class="md-embed"><div class="md-embed-label">Markdown</div><div class="md-embed-body">${renderSimpleMarkdown(body, depth + 1)}</div></div>`,
        )
      } else {
        blocks.push(`<pre class="md-code mono"><code>${escapeHtml(body)}</code></pre>`)
      }
      continue
    }

    // 分割线（--- / *** / ___）
    if (isHorizontalRule(trimmed)) {
      blocks.push('<hr class="md-hr">')
      i++
      continue
    }

    // 标题（# ~ ######）
    const heading = /^(#{1,6})\s+(.+)$/.exec(trimmed)
    if (heading) {
      const rawLevel = heading[1].length
      const tagLevel = Math.min(rawLevel + 1, 6)
      blocks.push(`<h${tagLevel} class="md-h md-h${Math.min(rawLevel, 4)}">${formatInline(heading[2])}</h${tagLevel}>`)
      i++
      continue
    }

    // GFM 管道表格（表头行 + 分隔对齐行 + 若干数据行）
    if (isTableStart(lines, i)) {
      const { html, nextIndex } = parseTableBlock(lines, i)
      blocks.push(html)
      i = nextIndex
      continue
    }

    // 引用块（> ...）
    if (/^\s*>\s?/.test(line)) {
      const quoteLines: string[] = []
      while (i < lines.length && /^\s*>\s?/.test(lines[i])) {
        quoteLines.push(lines[i].replace(/^\s*>\s?/, ''))
        i++
      }
      blocks.push(`<blockquote class="md-quote">${renderSimpleMarkdown(quoteLines.join('\n'), depth + 1)}</blockquote>`)
      continue
    }

    // 有序或无序列表（支持缩进子列表与 `- [ ]` / `- [x]` 任务项）
    const firstList = matchListLine(line)
    if (firstList) {
      const { html, nextIndex } = parseListBlock(lines, i, firstList.indent, firstList.ordered)
      blocks.push(html)
      i = nextIndex
      continue
    }

    // 普通段落
    const para: string[] = []
    while (i < lines.length && !isBlockBoundary(lines, i)) {
      para.push(formatInline(lines[i]))
      i++
    }
    blocks.push(`<p class="md-p">${para.join('<br>')}</p>`)
  }

  return blocks.join('\n')
}

function matchFenceOpen(line: string): { char: '`' | '~'; len: number; lang: string } | null {
  const m = /^\s*(`{3,}|~{3,})\s*([^\s`~]*)\s*$/.exec(line)
  if (!m) return null
  return {
    char: m[1][0] as '`' | '~',
    len: m[1].length,
    lang: m[2].toLowerCase(),
  }
}

function isFenceClose(line: string, char: '`' | '~', minLen: number): boolean {
  const trimmed = line.trim()
  if (trimmed.length < minLen) return false
  for (let i = 0; i < trimmed.length; i++) {
    if (trimmed[i] !== char) return false
  }
  return true
}

/**
 * 判断围栏块是否为嵌套 Markdown 模板：
 * 显式标注 markdown/md，或无语言标签但首行就是 Markdown 标题且含表格/列表结构
 */
function isMarkdownFence(lang: string, body: string): boolean {
  if (lang === 'markdown' || lang === 'md') return true
  if (lang !== '') return false
  const firstNonEmpty = body.split('\n').find((l) => l.trim() !== '')?.trim() ?? ''
  if (!/^#{1,4}\s+\S/.test(firstNonEmpty)) return false
  return /\n\s*[-*]\s+\S/.test(body) || /\n\s*\|.+\|\s*\n\s*\|[:\-\s|]+\|/.test(body)
}

function isHorizontalRule(trimmed: string): boolean {
  return /^(?:[-*_]\s*){3,}$/.test(trimmed) && !/[^-*_\s]/.test(trimmed)
}

function isBlockBoundary(lines: string[], index: number): boolean {
  const line = lines[index]
  const trimmed = line.trim()
  if (trimmed === '') return true
  if (matchFenceOpen(line)) return true
  if (isHorizontalRule(trimmed)) return true
  if (/^(#{1,6})\s+/.test(trimmed)) return true
  if (/^\s*>\s?/.test(line)) return true
  if (isTableStart(lines, index)) return true
  if (matchListLine(line)) return true
  return false
}

// ---------------------------------------------------------------------------
// GFM 表格解析
// ---------------------------------------------------------------------------

type ColAlign = 'left' | 'center' | 'right'

function isTableStart(lines: string[], index: number): boolean {
  if (index + 1 >= lines.length) return false
  const header = lines[index].trim()
  const delim = lines[index + 1].trim()
  if (!header.includes('|') || !delim.includes('|')) return false
  return parseTableAlignments(delim) !== null
}

function parseTableAlignments(line: string): ColAlign[] | null {
  const cells = splitTableRow(line)
  if (cells.length === 0) return null
  const aligns: ColAlign[] = []
  for (const raw of cells) {
    const cell = raw.trim()
    if (!/^:?-{1,}:?$/.test(cell)) return null
    const left = cell.startsWith(':')
    const right = cell.endsWith(':')
    if (left && right) aligns.push('center')
    else if (right) aligns.push('right')
    else aligns.push('left')
  }
  return aligns
}

/** 切分表格单元格：忽略行内反引号与转义管道符 `\|` */
function splitTableRow(line: string): string[] {
  let trimmed = line.trim()
  if (trimmed.startsWith('|')) trimmed = trimmed.slice(1)
  if (trimmed.endsWith('|') && !trimmed.endsWith('\\|')) {
    trimmed = trimmed.slice(0, -1)
  }

  const cells: string[] = []
  let current = ''
  let inCode = false
  for (let i = 0; i < trimmed.length; i++) {
    const ch = trimmed[i]
    if (ch === '\\' && i + 1 < trimmed.length && trimmed[i + 1] === '|') {
      current += '|'
      i++
      continue
    }
    if (ch === '`') {
      inCode = !inCode
      current += ch
      continue
    }
    if (ch === '|' && !inCode) {
      cells.push(current.trim())
      current = ''
      continue
    }
    current += ch
  }
  cells.push(current.trim())
  return cells
}

function parseTableBlock(lines: string[], startIndex: number): { html: string; nextIndex: number } {
  const headers = splitTableRow(lines[startIndex])
  const aligns = parseTableAlignments(lines[startIndex + 1]) ?? []
  const colCount = Math.max(headers.length, aligns.length)

  const alignAttr = (col: number): string => {
    const a = aligns[col]
    return a && a !== 'left' ? ` style="text-align:${a}"` : ''
  }

  const theadCells: string[] = []
  for (let c = 0; c < colCount; c++) {
    theadCells.push(`<th${alignAttr(c)}>${formatInline(headers[c] ?? '')}</th>`)
  }

  const bodyRows: string[] = []
  let i = startIndex + 2
  while (i < lines.length) {
    const trimmed = lines[i].trim()
    if (
      trimmed === '' ||
      !trimmed.includes('|') ||
      lines[i].trimStart().startsWith('```') ||
      /^(#{1,6})\s+/.test(trimmed) ||
      isHorizontalRule(trimmed)
    ) {
      break
    }
    const rowCells = splitTableRow(lines[i])
    const tds: string[] = []
    for (let c = 0; c < colCount; c++) {
      tds.push(`<td${alignAttr(c)}>${formatInline(rowCells[c] ?? '')}</td>`)
    }
    bodyRows.push(`<tr>${tds.join('')}</tr>`)
    i++
  }

  const bodyHtml = bodyRows.length > 0 ? `<tbody>${bodyRows.join('')}</tbody>` : ''
  return {
    html: `<div class="md-table-wrap"><table class="md-table"><thead><tr>${theadCells.join('')}</tr></thead>${bodyHtml}</table></div>`,
    nextIndex: i,
  }
}

// ---------------------------------------------------------------------------
// 嵌套列表与任务复选框解析
// ---------------------------------------------------------------------------

interface ListMatch {
  indent: number
  ordered: boolean
  text: string
  taskState: 'unchecked' | 'checked' | null
}

function matchListLine(line: string): ListMatch | null {
  const m = /^(\s*)([-*]|\d+\.)\s+(.+)$/.exec(line)
  if (!m) return null
  const ordered = /^\d+\.$/.test(m[2])
  let text = m[3]
  let taskState: 'unchecked' | 'checked' | null = null
  if (!ordered) {
    const task = /^\[([ xX])\]\s+(.+)$/.exec(text)
    if (task) {
      taskState = task[1].toLowerCase() === 'x' ? 'checked' : 'unchecked'
      text = task[2]
    }
  }
  return {
    indent: m[1].replace(/\t/g, '  ').length,
    ordered,
    text,
    taskState,
  }
}

function parseListBlock(
  lines: string[],
  startIndex: number,
  baseIndent: number,
  ordered: boolean,
): { html: string; nextIndex: number } {
  const tag = ordered ? 'ol' : 'ul'
  const items: string[] = []
  let hasTask = false
  let i = startIndex

  while (i < lines.length) {
    // 跳过列表中项与项之间的单个空行，前提是后续仍紧跟同层级列表项
    if (lines[i].trim() === '') {
      let peek = i + 1
      while (peek < lines.length && lines[peek].trim() === '') peek++
      const nextItem = peek < lines.length ? matchListLine(lines[peek]) : null
      if (nextItem && nextItem.indent === baseIndent && nextItem.ordered === ordered) {
        i = peek
        continue
      }
      break
    }

    const cur = matchListLine(lines[i])
    if (!cur || cur.indent !== baseIndent || cur.ordered !== ordered) {
      break
    }

    let itemHtml = formatInline(cur.text)
    const taskState = cur.taskState
    if (taskState) hasTask = true
    i++

    // 收集缩进更深的子列表（如 `1. 标题` 下方的 `   - 子项`）
    while (i < lines.length) {
      const sub = matchListLine(lines[i])
      if (sub && sub.indent > baseIndent) {
        const nested = parseListBlock(lines, i, sub.indent, sub.ordered)
        itemHtml += nested.html
        i = nested.nextIndex
        continue
      }
      break
    }

    if (taskState) {
      const checkedAttr = taskState === 'checked' ? 'true' : 'false'
      items.push(
        `<li class="md-task-item"><span class="md-check" data-checked="${checkedAttr}" aria-hidden="true"></span><div class="md-task-body">${itemHtml}</div></li>`,
      )
    } else {
      items.push(`<li>${itemHtml}</li>`)
    }
  }

  const clsParts = [baseIndent > 0 ? 'md-sublist' : 'md-list']
  if (hasTask) clsParts.push('md-task-list')
  return {
    html: `<${tag} class="${clsParts.join(' ')}">${items.join('')}</${tag}>`,
    nextIndex: i,
  }
}

// ---------------------------------------------------------------------------
// 行内转义与样式
// ---------------------------------------------------------------------------

function escapeHtml(text: string): string {
  return text
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;')
}

function formatInline(raw: string): string {
  // 先抽出行内代码段，避免代码里的 `*` / `~` 被误当成强调语法
  let sentinel = 'FIZZRA_CODE_SPAN_'
  while (raw.includes(sentinel)) {
    sentinel += 'X'
  }
  const codeSpans: string[] = []
  const withPlaceholders = raw.replace(/`([^`]+)`/g, (_match, code: string) => {
    const idx = codeSpans.length
    codeSpans.push(`<code class="md-inline mono">${escapeHtml(code)}</code>`)
    return `${sentinel}${idx}_END`
  })

  const formatted = escapeHtml(withPlaceholders)
    .replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>')
    .replace(/~~([^~]+)~~/g, '<del>$1</del>')
    .replace(/(^|[^*])\*([^*\n]+)\*(?!\*)/g, '$1<em>$2</em>')

  let restored = formatted
  for (let idx = 0; idx < codeSpans.length; idx++) {
    restored = restored.replace(`${sentinel}${idx}_END`, () => codeSpans[idx] ?? '')
  }
  return restored
}
