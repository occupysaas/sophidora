// The editor's model of a document. Whatever Gidora doesn't know is carried
// along unchanged: unknown content as a block of its own, unknown marks and
// attributes on what they belong to. So saving an edit never loses them.
import { Schema, type Attrs, type MarkSpec, type Node as EditorNode, type NodeSpec } from 'prosemirror-model'
import { isSafeLink, nodes, type Doc, type Mark, type Node } from './doc.ts'
import { pictureText } from './pictures.ts'
import { TableMap } from 'prosemirror-tables'

const extra = { extra: { default: null } }
const block = (spec: NodeSpec): NodeSpec => ({ group: 'block', ...spec, attrs: { ...extra, ...spec.attrs } })
const inline = { group: 'inline', inline: true }
const json = { json: { validate: 'object' } }
const fromPage = (kind: string) => ({
  tag: `[data-${kind}]`,
  getAttrs: (dom: HTMLElement) => {
    try {
      const value: unknown = JSON.parse(dom.getAttribute(`data-${kind}`)!)
      return value && typeof value === 'object' ? { json: value } : false
    } catch {
      return false
    }
  },
})
/** The columns of a pasted cell. Some pages write a high number for "all of them". */
function columns(cell: HTMLTableCellElement) {
  if (cell.colSpan <= 50) return cell.colSpan
  return Math.max(1, ...[...(cell.closest('table')?.rows ?? [])].map((row) => row.cells.length))
}
const cell = (tag: 'td' | 'th', role: string): NodeSpec => ({
  content: 'block+',
  tableRole: role,
  isolating: true,
  // The package needs `colwidth`. Widths stay in `extra`, or it would copy them to other cells.
  attrs: { colspan: { default: 1 }, rowspan: { default: 1 }, colwidth: { default: null }, ...extra },
  parseDOM: [{ tag, getAttrs: (dom) => ({ colspan: columns(dom as HTMLTableCellElement), rowspan: Math.max(1, (dom as HTMLTableCellElement).rowSpan) }) }],
  toDOM: ({ attrs }) => [tag, { ...(attrs.colspan > 1 && { colspan: attrs.colspan }), ...(attrs.rowspan > 1 && { rowspan: attrs.rowspan }) }, 0],
})
const mark = (tags: string[], spec: MarkSpec = {}): MarkSpec => ({ parseDOM: tags.map((tag) => ({ tag })), toDOM: () => [tags[0]!, 0], ...spec })

export const schema = new Schema({
  nodes: {
    doc: { content: 'block+' },
    paragraph: block({ content: 'inline*', parseDOM: [{ tag: 'p' }], toDOM: () => ['p', { dir: 'auto' }, 0] }),
    heading: block({
      content: 'inline*',
      defining: true,
      attrs: { level: { default: 2 } },
      parseDOM: [1, 2, 3, 4, 5, 6].map((n) => ({ tag: `h${n}`, getAttrs: (dom: HTMLElement) => ({ level: Number(dom.dataset.level) || n }) })),
      toDOM: (node) => [headingTag(node.attrs.level), { dir: 'auto', 'data-level': node.attrs.level }, 0],
    }),
    bulletList: block({ content: 'listItem+', parseDOM: [{ tag: 'ul' }], toDOM: () => ['ul', { dir: 'auto' }, 0] }),
    orderedList: block({
      content: 'listItem+',
      attrs: { order: { default: null } },
      parseDOM: [{ tag: 'ol', getAttrs: (dom) => ({ order: dom.hasAttribute('start') ? Number(dom.getAttribute('start')) || null : null }) }],
      toDOM: (node) => ['ol', { dir: 'auto', start: node.attrs.order }, 0],
    }),
    listItem: { content: 'block+', defining: true, attrs: extra, parseDOM: [{ tag: 'li' }], toDOM: () => ['li', 0] },
    blockquote: block({ content: 'block+', defining: true, parseDOM: [{ tag: 'blockquote' }], toDOM: () => ['blockquote', { dir: 'auto' }, 0] }),
    codeBlock: block({
      content: 'text*',
      marks: '',
      code: true,
      defining: true,
      attrs: { language: { default: null } },
      parseDOM: [{ tag: 'pre', preserveWhitespace: 'full' }],
      toDOM: () => ['pre', { dir: 'ltr' }, ['code', 0]],
    }),
    table: block({
      content: 'tableRow+',
      tableRole: 'table',
      isolating: true,
      parseDOM: [{ tag: 'table' }],
      toDOM: () => ['div', { class: 'rich-table' }, ['table', ['tbody', 0]]],
    }),
    // A row can be empty if cells above reach into all of it.
    tableRow: { content: '(tableCell | tableHeader)*', tableRole: 'row', attrs: extra, parseDOM: [{ tag: 'tr' }], toDOM: () => ['tr', 0] },
    tableCell: cell('td', 'cell'),
    tableHeader: cell('th', 'header_cell'),
    rule: block({ parseDOM: [{ tag: 'hr' }], toDOM: () => ['hr'] }),
    unknownBlock: { group: 'block', atom: true, attrs: json, parseDOM: [fromPage('unknown-block')], toDOM: (node) => ['div', { 'data-unknown-block': JSON.stringify(node.attrs.json) }] },
    // `json` is the whole node as it was, and `alt` the description now.
    picture: {
      group: 'block',
      atom: true,
      attrs: { ...json, alt: { default: '' } },
      leafText: (node) => node.attrs.alt,
      parseDOM: [{
        tag: '[data-picture]',
        getAttrs: (dom) => {
          const found = fromPage('picture').getAttrs(dom)
          return found && isPicture(found.json as Node) ? { ...found, alt: pictureText((found.json as Node).content![0]) } : false
        },
      }],
      toDOM: (node) => ['div', { 'data-picture': JSON.stringify(pictureOut(node)) }],
    },
    text: { group: 'inline' },
    mention: {
      ...inline,
      atom: true,
      attrs: { id: { default: null }, text: { default: null }, ...extra },
      leafText: (node) => node.attrs.text ?? '',
      parseDOM: [{ tag: '[data-mention]', getAttrs: (dom) => ({ id: dom.dataset.mention, text: dom.textContent }) }],
      toDOM: (node) => ['bdi', { 'data-mention': node.attrs.id }, node.attrs.text ?? ''],
    },
    hardBreak: { ...inline, attrs: extra, selectable: false, linebreakReplacement: true, parseDOM: [{ tag: 'br' }], toDOM: () => ['br'] },
    unknownInline: { ...inline, atom: true, attrs: json, parseDOM: [fromPage('unknown-inline')], toDOM: (node) => ['span', { 'data-unknown-inline': JSON.stringify(node.attrs.json) }] },
  },
  marks: {
    link: {
      inclusive: false,
      attrs: { href: {}, ...extra },
      parseDOM: [{ tag: 'a[href]', getAttrs: (dom) => (isSafeLink(dom.getAttribute('href')) ? { href: dom.getAttribute('href') } : false) }],
      toDOM: (m) => ['a', { href: isSafeLink(m.attrs.href) ? m.attrs.href : null }, 0],
    },
    strong: mark(['strong', 'b']),
    em: mark(['em', 'i']),
    strike: mark(['s', 'del', 'strike']),
    code: mark(['code']),
    // Several can be on one piece of text, so they don't replace each other.
    unknownMark: { attrs: json, excludes: '', toDOM: () => ['span', 0] },
  },
})

/** The page's own headings are levels 1 and 2. */
export const headingTag = (level: unknown) => `h${Math.min(6, Math.max(1, Number(level) || 1) + 2)}`

const own: Record<string, string[]> = { heading: ['level'], orderedList: ['order'], codeBlock: ['language'], link: ['href'], mention: ['id', 'text'] }
const plainMarks = new Set(['strong', 'em', 'strike', 'code'])

const cellTypes = ['tableCell', 'tableHeader']
const isSpan = (value: unknown) => value === undefined || (Number.isInteger(value) && Number(value) >= 1 && Number(value) <= 1000)
const mostPlaces = 20_000

/** The table for the editor, or undefined if the editor couldn't handle it. */
function tableIn(node: Node): object | undefined {
  const rows = node.content ?? []
  const cells = rows.flatMap((row) => row.content ?? [])
  if (!cells.length || !cells.every((c) => cellTypes.includes(c.type) && isSpan(c.attrs?.colspan) && isSpan(c.attrs?.rowspan))) return
  // Before the map is made, because that takes the memory.
  if (rows.length * Math.max(...rows.map((row) => (row.content ?? []).reduce((sum, c) => sum + Number(c.attrs?.colspan ?? 1), 0))) > mostPlaces) return
  try {
    const table = schema.nodeFromJSON(known(node))
    table.check()
    const { width, height, problems } = TableMap.get(table)
    if (width * height > mostPlaces) return
    // The package would add missing cells to the first row at its start.
    const missing = (at: number) => problems?.reduce((sum, p) => (p.type === 'missing' && p.row === at ? sum + p.n : sum), 0) ?? 0
    const filled = rows.map((row, i) => (missing(i) ? { ...row, content: [...(row.content ?? []), ...Array.from({ length: missing(i) }, () => ({ type: 'tableCell' }))] } : row))
    return known({ ...node, content: filled })
  } catch {
    return
  }
}

/** The attributes of a cell to save. `was` is what it had, so that nothing changes without need. */
function cellOut({ colspan, rowspan }: Attrs, was: Attrs = {}) {
  const { colspan: across = 1, rowspan: _, colwidth, ...others } = was
  return {
    ...others,
    ...((colspan !== 1 || 'colspan' in was) && { colspan }),
    ...((rowspan !== 1 || 'rowspan' in was) && { rowspan }),
    // The widths have one entry for each column.
    ...(colwidth !== undefined && colspan === across && { colwidth }),
  }
}

/** With a caption or several files, it goes through the editor as unknown content. */
const isPicture = (node: Node) => node.type === 'mediaSingle' && Array.isArray(node.content) && node.content.length === 1 && node.content[0]?.type === 'media'

/** The document's node for a picture in the editor. */
export function pictureOut({ attrs }: EditorNode): Node {
  const node = attrs.json as Node
  const media = node.content![0]!
  if (attrs.alt === pictureText(media)) return node
  const { alt: _, ...rest } = media.attrs ?? {}
  return { ...node, content: [{ ...media, attrs: { ...rest, ...(attrs.alt && { alt: attrs.alt }) } }] }
}

export const pictureNode = (node: Node) => schema.nodeFromJSON(nodeIn(node, false))

/** Separates the attributes that the editor uses from the rest. */
function split(type: string, attrs: Attrs = {}) {
  const known: Record<string, unknown> = {}
  const rest: Record<string, unknown> = {}
  for (const [name, value] of Object.entries(attrs)) (own[type]?.includes(name) ? known : rest)[name] = value
  return { known, rest: Object.keys(rest).length > 0 ? rest : undefined }
}

function markIn(m: Mark) {
  const { known, rest } = split(m.type, m.attrs)
  if (m.type === 'link') return { type: 'link', attrs: { ...known, extra: rest ?? null } }
  return plainMarks.has(m.type) && !rest ? { type: m.type } : { type: 'unknownMark', attrs: { json: m } }
}

function nodeIn(node: Node, inText: boolean): object {
  const { type, text, attrs, content, ...others } = node
  const { marks, ...unusual } = others
  if (type === 'text' && !attrs && Object.keys(unusual).length === 0) return { type, text, marks: marks?.map(markIn) }
  if (!inText && isPicture(node)) return { type: 'picture', attrs: { json: node, alt: pictureText(content![0]) } }
  if (!schema.nodes[type] || type === 'text' || type === 'picture' || type === 'doc' || type.startsWith('unknown')) return { type: inText ? 'unknownInline' : 'unknownBlock', attrs: { json: node } }
  if (type === 'table') return (!inText && tableIn(node)) || { type: inText ? 'unknownInline' : 'unknownBlock', attrs: { json: node } }
  return known(node)
}

/** A node of a type that the editor has. */
function known({ type, text: _, attrs, marks, content, ...others }: Node): object {
  const isCell = cellTypes.includes(type)
  const { known: own, rest } = isCell ? { known: { colspan: attrs?.colspan ?? 1, rowspan: attrs?.rowspan ?? 1 }, rest: attrs } : split(type, attrs)
  const kept = { ...others, ...(rest && { attrs: rest }), ...(marks && { marks }) }
  const holdsText = schema.nodes[type]!.inlineContent
  const inside = isCell && !content?.length ? [{ type: 'paragraph' }] : content
  return { type, attrs: { ...own, extra: Object.keys(kept).length > 0 ? kept : null }, content: inside?.map((n) => nodeIn(n, holdsText)) }
}

/** The document for the editor, or null if it is built in a way that the
 * editor can't keep. */
export function toEditor(doc: Doc | null | undefined): EditorNode | null {
  try {
    const content = (doc ? nodes(doc) : []).map((n) => nodeIn(n, false))
    const node = schema.nodeFromJSON({ type: 'doc', content: content.length > 0 ? content : [{ type: 'paragraph' }] })
    node.check()
    return node
  } catch {
    return null
  }
}

function nodeOut(node: EditorNode): Node {
  if (node.type.name === 'picture') return pictureOut(node)
  const { json: unknown, extra: kept, ...known } = node.attrs
  if (unknown) return unknown as Node
  const attrs = cellTypes.includes(node.type.name) ? cellOut(known, kept?.attrs) : { ...Object.fromEntries(Object.entries(known).filter(([, value]) => value !== null)), ...kept?.attrs }
  const marks = node.marks.map((m): Mark => (m.attrs.json as Mark | undefined) ?? (m.type.name === 'link' ? { type: 'link', attrs: { href: m.attrs.href, ...m.attrs.extra } } : { type: m.type.name }))
  return {
    ...kept,
    type: node.type.name,
    ...(node.isText && { text: node.text }),
    ...(Object.keys(attrs).length > 0 && { attrs }),
    ...(marks.length > 0 && { marks }),
    ...(node.childCount > 0 && { content: node.children.map(nodeOut) }),
  }
}

/** The document to save, without empty lines at the end. Null if it's empty. */
export function fromEditor(doc: EditorNode): Doc | null {
  const content = doc.children.map(nodeOut)
  while (content.at(-1)?.type === 'paragraph' && !content.at(-1)!.content) content.pop()
  return content.length > 0 ? ({ type: 'doc', version: 1, content } as unknown as Doc) : null
}
