// The editor's model of a page. Adapted from Gidora. Whatever the editor doesn't
// know is carried along unchanged: unknown content as a block of its own, other
// attributes in `extra` of what they belong to. So saving never loses them.
import { Fragment, Schema, type Mark as EditorMark, type MarkSpec, type Node as EditorNode, type NodeSpec } from 'prosemirror-model'
import { TableMap } from 'prosemirror-tables'
import { formats, isSafeLink, startOf, type Doc, type Mark, type Node } from './doc'
import { pixels, readWidths, widthsIn, withWidth, writeWidths } from './tables/widths'

type Attrs = Record<string, unknown>
const extra = { extra: { default: null } }
const json = { json: { validate: 'object' } }
/** Reads an object that toDOM wrote into the page, for copying inside the editor. */
function fromPage(dom: HTMLElement, name: string): Attrs | null {
  try {
    const value: unknown = JSON.parse(dom.getAttribute(name) ?? 'null')
    return value && typeof value === 'object' && !Array.isArray(value) ? (value as Attrs) : null
  } catch {
    return null
  }
}
/** What toDOM and parseDOM do with `extra`. */
const kept = (node: EditorNode) => (node.attrs.extra ? { 'data-extra': JSON.stringify(node.attrs.extra) } : {})
const block = (spec: NodeSpec): NodeSpec => ({ group: 'block', ...spec, attrs: { ...extra, ...spec.attrs } })
/** A block that holds others and is only an element with a class. */
const frame = (tag: string, name: string, content: string, spec: NodeSpec = {}): NodeSpec => ({
  content,
  attrs: extra,
  isolating: true,
  parseDOM: [{ tag: `${tag}[data-type=${name}]`, priority: 60, getAttrs: (dom) => ({ extra: fromPage(dom, 'data-extra') }) }],
  toDOM: (node) => [tag, { 'data-type': name, ...(name === 'layoutSection' && { class: 'page-columns', 'data-columns': node.attrs.extra?.columns }), ...kept(node) }, 0],
  ...spec,
})
/** The columns of a pasted cell. Some pages write a high number for "all of them". */
function columns(cell: HTMLTableCellElement) {
  if (cell.colSpan <= 50) return cell.colSpan
  return Math.max(1, ...[...(cell.closest('table')?.rows ?? [])].map((row) => row.cells.length))
}
const cell = (tag: 'td' | 'th'): NodeSpec => ({
  tableRole: tag === 'td' ? 'cell' : 'header_cell',
  content: 'block+',
  isolating: true,
  // The widths of the columns that it covers, in pixels.
  attrs: { colspan: { default: 1 }, rowspan: { default: 1 }, colwidth: { default: null }, ...extra },
  parseDOM: [{
    tag,
    getAttrs: (dom) => {
      const [across, down] = [columns(dom as HTMLTableCellElement), (dom as HTMLTableCellElement).rowSpan]
      const widths = (dom.dataset.widths ?? '').split(',').map(Number)
      return {
        colspan: Math.max(1, across),
        rowspan: Math.max(1, down),
        colwidth: widths.length === across && widths.some(Boolean) && widths.every((w) => Number.isInteger(w) && w >= 0) ? widths : null,
        extra: fromPage(dom, 'data-extra'),
      }
    },
  }],
  toDOM: (node) => [tag, { ...(node.attrs.colspan > 1 && { colspan: node.attrs.colspan }), ...(node.attrs.rowspan > 1 && { rowspan: node.attrs.rowspan }), ...(node.attrs.colwidth && { 'data-widths': node.attrs.colwidth.join() }), ...kept(node) }, 0],
})
const mark = (tags: string[], spec: MarkSpec = {}): MarkSpec => ({ parseDOM: tags.map((tag) => ({ tag })), toDOM: () => [tags[0]!, 0], ...spec })
const unknown = (tag: string): NodeSpec => ({
  atom: true,
  attrs: json,
  parseDOM: [{ tag: `${tag}[data-unknown]`, priority: 60, getAttrs: (dom) => { const found = fromPage(dom, 'data-unknown'); return found ? { json: found } : false } }],
  toDOM: (node) => [tag, { 'data-unknown': JSON.stringify(node.attrs.json) }],
})

export const schema = new Schema({
  nodes: {
    doc: { content: 'block+' },
    paragraph: block({ content: 'inline*', attrs: { bare: { default: null } }, parseDOM: [{ tag: 'p' }], toDOM: () => ['p', { dir: 'auto' }, 0] }),
    heading: block({
      content: 'inline*',
      defining: true,
      attrs: { level: { default: 1 } },
      parseDOM: [1, 2, 3, 4, 5, 6].map((n) => ({ tag: `h${n}`, getAttrs: (dom: HTMLElement) => ({ level: Number(dom.dataset.level) || n }) })),
      toDOM: (node) => [headingTag(node.attrs.level), { dir: 'auto', 'data-level': node.attrs.level }, 0],
    }),
    bulletList: block({ content: 'listItem+', parseDOM: [{ tag: 'ul' }], toDOM: () => ['ul', 0] }),
    orderedList: block({
      content: 'listItem+',
      parseDOM: [{ tag: 'ol', getAttrs: (dom) => ({ extra: Number(dom.getAttribute('start') ?? 1) === 1 ? null : startAt(Number(dom.getAttribute('start'))) }) }],
      toDOM: (node) => ['ol', { start: startOf(node.attrs.extra ?? {}) }, 0],
    }),
    listItem: { content: 'block+', defining: true, attrs: extra, parseDOM: [{ tag: 'li' }], toDOM: () => ['li', 0] },
    taskList: block({ content: 'taskItem+', parseDOM: [{ tag: 'ul[data-type=tasks]', priority: 60 }], toDOM: () => ['ul', { 'data-type': 'tasks', class: 'page-tasks' }, 0] }),
    // The number that a program knows a task by isn't copied with it.
    taskItem: {
      content: 'block+',
      defining: true,
      attrs: { id: { default: null }, status: { default: 'incomplete' }, ...extra },
      parseDOM: [{ tag: 'li[data-status]', priority: 60, getAttrs: (dom) => ({ status: dom.dataset.status === 'complete' ? 'complete' : 'incomplete' }) }],
      toDOM: (node) => ['li', { 'data-status': node.attrs.status }, 0],
    },
    blockquote: block({ content: 'block+', defining: true, parseDOM: [{ tag: 'blockquote' }], toDOM: () => ['blockquote', 0] }),
    codeBlock: block({
      content: 'text*',
      marks: '',
      code: true,
      defining: true,
      attrs: { language: { default: null } },
      parseDOM: [{ tag: 'pre', preserveWhitespace: 'full', getAttrs: (dom) => ({ language: dom.dataset.language ?? null, extra: fromPage(dom, 'data-extra') }) }],
      toDOM: (node) => ['pre', { dir: 'ltr', 'data-language': node.attrs.language, ...kept(node) }, ['code', 0]],
    }),
    table: block({
      content: 'tableRow+',
      tableRole: 'table',
      // How many columns the page's own `columns` are for.
      attrs: { columnsFor: { default: null } },
      isolating: true,
      parseDOM: [{ tag: 'table', getAttrs: (dom) => ({ extra: fromPage(dom, 'data-extra') }) }],
      toDOM: (node) => ['div', { class: 'page-table' }, ['table', kept(node), ['tbody', 0]]],
    }),
    // A row can be empty if cells above reach into all of it.
    tableRow: { tableRole: 'row', content: '(tableCell | tableHeader)*', attrs: extra, parseDOM: [{ tag: 'tr' }], toDOM: () => ['tr', 0] },
    tableCell: cell('td'),
    tableHeader: cell('th'),
    rule: block({ parseDOM: [{ tag: 'hr' }], toDOM: () => ['hr'] }),
    // A macro with text in it, whatever its name. Others are unknown blocks.
    macro: frame('div', 'macro', 'block+', { group: 'block' }),
    layout: frame('div', 'layout', 'layoutSection+', { group: 'block' }),
    layoutSection: frame('div', 'layoutSection', 'layoutColumn+'),
    layoutColumn: frame('div', 'layoutColumn', 'block+'),
    unknownBlock: { group: 'block', ...unknown('div') },
    text: { group: 'inline' },
    hardBreak: { group: 'inline', inline: true, attrs: extra, selectable: false, linebreakReplacement: true, parseDOM: [{ tag: 'br' }], toDOM: () => ['br'] },
    // Pictures, links without a text of their own, emoji and so on.
    unknownInline: {
      group: 'inline',
      inline: true,
      ...unknown('span'),
      parseDOM: [...unknown('span').parseDOM!, {
        tag: 'img[src]',
        getAttrs: (dom) => {
          const [src, alt] = [dom.getAttribute('src')!, dom.getAttribute('alt')]
          return /^https?:\/\//i.test(src) && { json: { type: 'image', attrs: { resource: { name: 'ri:url', attrs: { 'ri:value': src } }, ...(alt && { alt }) } } }
        },
      }],
    },
  },
  marks: {
    link: {
      inclusive: false,
      excludes: 'link resourceLink',
      attrs: { href: {}, ...extra },
      parseDOM: [{ tag: 'a[href]', getAttrs: (dom) => (isSafeLink(dom.getAttribute('href')) ? { href: dom.getAttribute('href') } : false) }],
      toDOM: (m) => ['a', { href: isSafeLink(m.attrs.href) ? m.attrs.href : null }, 0],
    },
    // A link to a page or file of the wiki, by its name.
    resourceLink: {
      inclusive: false,
      excludes: 'link resourceLink',
      attrs: json,
      parseDOM: [{ tag: 'span[data-link]', getAttrs: (dom) => { const found = fromPage(dom, 'data-link'); return found ? { json: found } : false } }],
      toDOM: (m) => ['span', { class: 'page-link', 'data-link': JSON.stringify(m.attrs.json) }, 0],
    },
    // Google Docs puts all that is copied into a <b> that isn't bold.
    strong: mark(['strong'], { parseDOM: [{ tag: 'strong' }, { tag: 'b', getAttrs: (dom) => !/^(normal|[1-5]00)$/.test(dom.style.fontWeight) && null }, { style: 'font-weight', getAttrs: (value) => /^(bold(er)?|[6-9]00)$/.test(value) && null }] }),
    em: mark(['em', 'i'], { parseDOM: [{ tag: 'em' }, { tag: 'i' }, { style: 'font-style=italic' }] }),
    underline: mark(['u']),
    strike: mark(['s', 'del', 'strike'], { parseDOM: [{ tag: 's' }, { tag: 'del' }, { tag: 'strike' }, { style: 'text-decoration=line-through' }] }),
    code: mark(['code', 'tt']),
    sub: mark(['sub'], { excludes: 'sub sup' }),
    sup: mark(['sup'], { excludes: 'sub sup' }),
    // Text that a comment is about. A copy of it isn't, so nothing reads it back.
    comment: { inclusive: false, excludes: '', attrs: { ref: {} }, toDOM: () => ['mark', { class: 'page-comment' }, 0] },
    // Other formatting. Several can be on one piece of text.
    format: {
      attrs: json,
      excludes: '',
      parseDOM: [{ tag: '[data-format]', priority: 60, getAttrs: (dom) => { const found = fromPage(dom, 'data-format'); return found ? { json: found } : false } }],
      toDOM: (m) => [formats[String((m.attrs.json as Mark).attrs?.name)] ?? 'span', { 'data-format': JSON.stringify(m.attrs.json) }, 0],
    },
  },
})

/** The title of the page is level 1. */
export const headingTag = (level: unknown) => `h${Math.min(6, Math.max(1, Number(level) || 1) + 1)}`
export const startAt = (start: number) => ({ storage: { start: String(start) } })

/** The attributes that the editor works with. The rest goes to `extra`. */
const own: Record<string, string[]> = { paragraph: ['bare'], heading: ['level'], codeBlock: ['language'], taskItem: ['id', 'status'], tableCell: ['colspan', 'rowspan'], tableHeader: ['colspan', 'rowspan'] }

function split(names: string[], attrs: Attrs = {}) {
  const known: Attrs = {}
  const rest: Attrs = {}
  for (const [name, value] of Object.entries(attrs)) (names.includes(name) ? known : rest)[name] = value
  return { known, extra: Object.keys(rest).length ? rest : null }
}

function markIn(m: Mark): EditorMark {
  const { marks } = schema
  if (m.type === 'link') {
    const { known, extra } = split(['href'], m.attrs)
    return marks.link!.create({ href: String(known.href ?? ''), extra })
  }
  if (m.type === 'resourceLink') return marks.resourceLink!.create({ json: m })
  if (m.type === 'comment') return marks.comment!.create({ ref: m.attrs?.ref })
  if (m.type === 'subsup') return marks[m.attrs?.type === 'sub' ? 'sub' : 'sup']!.create()
  const plain = m.type === 'format' && m.attrs?.name === 's' && !Object.keys(m.attrs.storage ?? {}).length
  if (plain) return marks.strike!.create()
  return ['strong', 'em', 'underline', 'code'].includes(m.type) ? marks[m.type]!.create() : marks.format!.create({ json: m })
}
function markOut(m: EditorMark): Mark {
  const name = m.type.name
  if (name === 'link') return { type: 'link', attrs: { ...m.attrs.extra, href: m.attrs.href } }
  if (name === 'resourceLink' || name === 'format') return m.attrs.json as Mark
  if (name === 'comment') return { type: name, attrs: { ref: m.attrs.ref } }
  if (name === 'sub' || name === 'sup') return { type: 'subsup', attrs: { type: name } }
  return name === 'strike' ? { type: 'format', attrs: { name: 's' } } : { type: name }
}

function nodeIn(node: Node, inText: boolean): EditorNode {
  const { type, text, attrs, content = [] } = node
  // Adds each to a set, which also leaves out one that is there twice.
  const marks = (node.marks ?? []).reduce<readonly EditorMark[]>((all, m) => markIn(m).addToSet(all), [])
  const asUnknown = () => (inText ? schema.nodes.unknownInline! : schema.nodes.unknownBlock!).create({ json: { ...node, marks: undefined } }, null, marks)
  if (type === 'text' && inText) return text ? schema.text(text, marks) : asUnknown()
  const kind = schema.nodes[type]
  if (!kind || type === 'text' || type === 'doc' || type.startsWith('unknown') || (type === 'macro' && !attrs?.rich)) return asUnknown()
  if (['tableRow', 'tableCell', 'tableHeader', 'listItem', 'taskItem', 'layoutSection', 'layoutColumn'].includes(type) ? inText : kind.isInline !== inText) return asUnknown()
  const { known, extra: rest } = split(own[type] ?? [], attrs)
  let extra = rest
  // Some hold nothing, but the editor needs a line to type in.
  const inside = content.length || kind.validContent(Fragment.empty) || type === 'layout' || type === 'layoutSection' ? content : [{ type: 'paragraph', attrs: { bare: true } }]
  const children = Fragment.from(kind.inlineContent ? inside.map((n) => nodeIn(n, true)) : linesIn(inside))
  if (type === 'tableCell' || type === 'tableHeader') {
    for (const name of ['colspan', 'rowspan']) known[name] = Math.max(1, Math.trunc(Number(known[name] ?? 1)) || 1)
    if (Number(known.colspan) > mostColumns) return asUnknown()
    // Some pages write a span of 1, which stays so.
    const ones = Object.fromEntries(['colspan', 'rowspan'].flatMap((name) => (attrs?.[name] === 1 ? [[name, 1]] : [])))
    if (Object.keys(ones).length) extra = { ...extra, ...ones }
  }
  // Not every program numbers its tasks. Only new ones get a number from us.
  if (type === 'taskItem') known.id ??= ''
  if (!kind.validContent(children)) return asUnknown()
  const made = kind.create({ ...known, extra }, children, marks)
  return type === 'table' ? (tableIn(made) ?? asUnknown()) : made
}

// What HTML allows, and what the editor can take without getting stuck.
const mostColumns = 1000
const mostCells = 200_000
/** Gives the cells the widths of their columns. */
function tableIn(table: EditorNode): EditorNode | undefined {
  const across = Math.max(...table.children.map((row) => row.children.reduce((sum, c) => sum + Number(c.attrs.colspan), 0)))
  if (across * table.childCount > mostCells) return
  const { width } = TableMap.get(table)
  let made = table.type.create({ ...table.attrs, columnsFor: width }, table.content)
  readWidths(table.attrs.extra?.columns).slice(0, width).forEach((size, col) => {
    if (!pixels(size)) return
    const attrs = new Map(withWidth(made, col, pixels(size)).map((c) => [c.pos, c.attrs]))
    let pos = 0
    made = made.copy(Fragment.from(made.children.map((row) => {
      pos++
      const cells = row.children.map((c) => {
        const now = attrs.has(pos) ? c.type.create(attrs.get(pos), c.content) : c
        pos += c.nodeSize
        return now
      })
      pos++
      return row.copy(Fragment.from(cells))
    })))
  })
  return made
}
/** The page's own columns if nothing changed them, or new ones. */
function columnsOut(table: EditorNode): string | undefined {
  const before = table.attrs.extra?.columns as string | undefined
  const widths = widthsIn(table)
  if (before !== undefined && table.attrs.columnsFor === widths.length) {
    const read = readWidths(before)
    if (widths.every((w, i) => w === pixels(read[i]))) return before
  }
  return widths.some(Boolean) ? writeWidths(widths) : undefined
}

/** Numbers the text that has no paragraph around it. Only two pieces that were
 * next to each other in the page follow each other in number: see linesOut. */
let pieces = 0
function linesIn(nodes: Node[]): EditorNode[] {
  let before = false
  return nodes.map((n) => {
    const node = nodeIn(n, false)
    const bare = !!node.attrs.bare
    if (bare) pieces += before ? 1 : 2
    before = bare
    return bare ? node.type.create({ ...node.attrs, bare: pieces }, node.content) : node
  })
}

/** The document for the editor, or null for a page that couldn't be read and is
 * kept whole. `added` says that its last line is only there to go on writing. */
export function toEditor(doc: Doc): { doc: EditorNode; added: boolean } | null {
  if (doc.content.length === 1 && doc.content[0]!.type === 'storage' && doc.content[0]!.attrs?.name === 'page') return null
  const nodes = linesIn(doc.content)
  const added = !nodes.at(-1)?.isTextblock
  if (added) nodes.push(schema.nodes.paragraph!.create())
  const all = schema.nodes.doc!.create(null, nodes)
  return schema.nodes.doc!.validContent(all.content) ? { doc: all, added } : null
}

function nodeOut(node: EditorNode): Node {
  const marks = node.marks.length ? { marks: node.marks.map(markOut) } : {}
  if (node.isText) return { type: 'text', text: node.text!, ...marks }
  if (node.attrs.json) {
    const { marks: _, ...rest } = node.attrs.json as Node
    return { ...rest, ...marks }
  }
  const { extra, columnsFor: _for, colwidth: _widths, ...known } = node.attrs
  const attrs = { ...extra, ...Object.fromEntries(Object.entries(known).filter(([, value]) => value !== null)), ...(known.bare && { bare: true }) }
  for (const name of ['colspan', 'rowspan']) if (known[name] === 1 && !extra?.[name]) delete attrs[name]
  if (node.type === schema.nodes.table) {
    const columns = columnsOut(node)
    if (columns) attrs.columns = columns
    else delete attrs.columns
  }
  return {
    type: node.type.name,
    ...(Object.keys(attrs).length > 0 && { attrs }),
    ...marks,
    ...(node.childCount > 0 && { content: node.inlineContent ? linksOut(node.children.map(nodeOut)) : linesOut(node.children) }),
  }
}

/** Some links can hold only plain text. With formatting in one, it becomes the other kind. */
function linksOut(nodes: Node[]): Node[] {
  const linkOf = (n: Node | undefined) => n?.marks?.find((m) => m.type === 'resourceLink' && m.attrs?.body === 'plain-text-link-body')
  for (let i = 0; i < nodes.length; ) {
    const link = linkOf(nodes[i])
    let end = i + 1
    if (link) {
      while (linkOf(nodes[end]) && JSON.stringify(linkOf(nodes[end])) === JSON.stringify(link)) end++
      if (nodes.slice(i, end).some((n) => n.type !== 'text' || n.marks!.length > 1)) {
        for (const n of nodes.slice(i, end)) n.marks = n.marks!.map((m) => (m.type === 'resourceLink' ? { ...m, attrs: { ...m.attrs, body: 'link-body' } } : m))
      }
    }
    i = end
  }
  return nodes
}

/** Text without a paragraph around it runs into other such text next to it, and
 * an empty one is nothing. So with others beside it, it becomes a paragraph. */
function linesOut(children: readonly EditorNode[]): Node[] {
  let before: number | undefined
  return children.map((child) => {
    const node = nodeOut(child)
    const bare = child.attrs.bare as number | undefined
    if (!bare) {
      before = undefined
      return node
    }
    const blank = child.content.size === 0 || (!child.textContent.trim() && child.children.every((c) => c.isText))
    if ((before && bare !== before + 1) || (blank && children.length > 1)) {
      const { bare: _, ...attrs } = node.attrs!
      before = undefined
      return { ...node, attrs }
    }
    before = bare
    return node
  })
}

/** The document to save. `added` is what toEditor said. */
export function fromEditor(doc: EditorNode, added: boolean): Doc {
  const last = doc.lastChild!
  const children = added && last.type === schema.nodes.paragraph && !last.content.size ? doc.children.slice(0, -1) : doc.children
  const content = linesOut(children)
  numberTasks(content)
  return { type: 'doc', content }
}

/** Gives each task a number of its own on the page. */
function numberTasks(content: Node[]) {
  const used = new Set<string>()
  const without: Node[] = []
  const look = (node: Node) => {
    if (node.type === 'taskItem') {
      const id = node.attrs?.id
      if (id === '') delete node.attrs!.id
      else if (typeof id === 'string' && !used.has(id)) used.add(id)
      else without.push(node)
    }
    node.content?.forEach(look)
  }
  content.forEach(look)
  let next = 1
  for (const node of without) {
    while (used.has(String(next))) next++
    used.add(String(next))
    node.attrs = { ...node.attrs, id: String(next) }
  }
}
