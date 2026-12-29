// What the editor's buttons and keys do. Adapted from Gidora.
import { baseKeymap, chainCommands, exitCode, setBlockType, toggleMark, wrapIn } from 'prosemirror-commands'
import { history, redo, undo } from 'prosemirror-history'
import { InputRule, inputRules, textblockTypeInputRule, undoInputRule, wrappingInputRule } from 'prosemirror-inputrules'
import { keymap } from 'prosemirror-keymap'
import { Fragment, type MarkType, type Node as EditorNode, type NodeType } from 'prosemirror-model'
import { liftListItem, sinkListItem, splitListItem, wrapInList } from 'prosemirror-schema-list'
import { Plugin, TextSelection, type Command, type EditorState } from 'prosemirror-state'
import { goToNextCell, tableEditing } from 'prosemirror-tables'
import { liftTarget } from 'prosemirror-transform'
import { Decoration, DecorationSet } from 'prosemirror-view'
import { isPicture } from '../files/files'
import { isSafeLink, startOf, textDirection } from './doc'
import { schema, startAt } from './schema'
import { dragColumns } from './tables/view'

const { nodes: n, marks: m } = schema
const lists = [n.bulletList!, n.orderedList!, n.taskList!]
export { redo, undo }

/** The closest of these around the cursor, with its depth. */
export function around(state: EditorState, ...types: NodeType[]) {
  const { $from } = state.selection
  for (let depth = $from.depth; depth > 0; depth--) if (types.includes($from.node(depth).type)) return { node: $from.node(depth), pos: $from.before(depth), depth }
}
export const currentList = (state: EditorState) => around(state, ...lists)?.node.type
export const inCode = (state: EditorState) => !!state.selection.$from.parent.type.spec.code

/** Runs a command on the kind of list item that the cursor is in. */
const onItem = (command: (type: NodeType) => Command): Command => {
  const [item, task] = [command(n.listItem!), command(n.taskItem!)]
  return (state, dispatch, view) => (around(state, n.listItem!, n.taskItem!)?.node.type === n.taskItem ? task : item)(state, dispatch, view)
}
export const indent = onItem(sinkListItem)
export const outdent = onItem(liftListItem)

export function hasMark(state: EditorState, type: MarkType) {
  const { empty, from, to, $from } = state.selection
  return empty ? !!type.isInSet(state.storedMarks ?? $from.marks()) : state.doc.rangeHasMark(from, to, type)
}

export function toggleList(type: NodeType): Command {
  return (state, dispatch) => {
    const list = around(state, ...lists)
    if (!list) return wrapInList(type)(state, dispatch)
    if (list.node.type === type) return outdent(state, dispatch)
    // The same items in another kind of list. Every position stays the same.
    const item = type === n.taskList ? n.taskItem! : n.listItem!
    const items = list.node.children.map((child) => (child.type === item ? child : item.create(null, child.content)))
    const tr = state.tr.replaceWith(list.pos, list.pos + list.node.nodeSize, type.create(null, Fragment.from(items)))
    dispatch?.(tr.setSelection(TextSelection.create(tr.doc, state.selection.anchor, state.selection.head)))
    return true
  }
}

export const toggleQuote: Command = (state, dispatch) => {
  const { $from, $to } = state.selection
  if (!around(state, n.blockquote!)) return wrapIn(n.blockquote!)(state, dispatch)
  const range = $from.blockRange($to, (node) => node.type === n.blockquote)
  const target = range && liftTarget(range)
  if (!range || target == null) return false
  dispatch?.(state.tr.lift(range, target))
  return true
}

/** The styles of a line, as the style list names them. */
export const setStyle = (style: string): Command => {
  if (style === 'code') return setBlockType(n.codeBlock!)
  return style === 'text' ? setBlockType(n.paragraph!) : setBlockType(n.heading!, { level: Number(style) })
}
export function currentStyle(state: EditorState): string {
  const { type, attrs } = state.selection.$from.parent
  return type === n.codeBlock ? 'code' : type === n.heading ? String(attrs.level) : 'text'
}

/** The link at the cursor and all the text it covers. A link to a page of the wiki has no address. */
export function currentLink(state: EditorState) {
  const { $from, from, to } = state.selection
  const linkIn = (marks: EditorNode['marks'] | undefined) => marks?.find((mark) => mark.type === m.link || mark.type === m.resourceLink)
  const at = $from.parent.childAfter($from.parentOffset)
  const before = $from.parent.childBefore($from.parentOffset)
  const link = linkIn(at.node?.marks) ?? (from === to ? linkIn(before.node?.marks) : undefined)
  if (!link) return
  let start = $from.start()
  let end = start
  let pos = start
  for (const child of $from.parent.children) {
    if (!link.isInSet(child.marks)) {
      if (pos >= from) break
      start = pos + child.nodeSize
    }
    pos += child.nodeSize
    end = pos
  }
  return { href: link.type === m.link ? String(link.attrs.href) : '', from: start, to: end }
}

/** Links the selected text, the link at the cursor, or the address itself. */
export const setLink = (href: string | null): Command => (state, dispatch) => {
  const link = currentLink(state)
  const { empty, ranges } = state.selection
  const mark = href === null ? undefined : m.link!.create({ href })
  // Several cells of a table are several ranges.
  const all = empty ? (link ? [link] : []) : ranges.map(({ $from, $to }) => ({ from: $from.pos, to: $to.pos }))
  const tr = state.tr
  for (const range of all) {
    tr.removeMark(range.from, range.to, m.link).removeMark(range.from, range.to, m.resourceLink)
    if (mark) tr.addMark(range.from, range.to, mark)
  }
  if (!all.length && mark) tr.replaceSelectionWith(schema.text(href!, [mark]), false)
  dispatch?.(tr.scrollIntoView())
  return true
}

/** Completes what a person typed as an address. Undefined if it isn't one. */
export function asAddress(typed: string): string | undefined {
  const text = typed.trim()
  if (!text || /\s/.test(text)) return
  if (isSafeLink(text)) return text
  if (/^[^@:/]+@[^@:/]+\.[^@:/]+$/.test(text)) return `mailto:${text}`
  if (/^[^:/?#@]+\.[^:/?#@.]+(?:[:/?#].*)?$/.test(text)) return `https://${text}`
}

export const addRule: Command = (state, dispatch) => {
  const { $to } = state.selection
  if ($to.depth === 0 || !$to.node(-1).canReplaceWith($to.indexAfter(-1), $to.indexAfter(-1), n.rule!)) return false
  const after = $to.after()
  const tr = state.tr.insert(after, [n.rule!.create(), n.paragraph!.create()])
  dispatch?.(tr.setSelection(TextSelection.create(tr.doc, after + 2)).scrollIntoView())
  return true
}

/** Goes on below a table, macro or layout, which Enter doesn't leave. */
const leaveBlock: Command = (state, dispatch) => {
  const { $from } = state.selection
  let depth = 1
  while (depth <= $from.depth && ![n.table, n.macro, n.layout].includes($from.node(depth).type)) depth++
  if (depth > $from.depth) return false
  const after = $from.after(depth)
  const tr = state.tr.insert(after, n.paragraph!.create())
  dispatch?.(tr.setSelection(TextSelection.create(tr.doc, after + 1)).scrollIntoView())
  return true
}

// Two empty lines at the end of code go on below it. Phones have no other way.
const leaveCode: Command = (state, dispatch) => {
  const { $from, empty } = state.selection
  if (!empty || !inCode(state) || $from.parentOffset < $from.parent.content.size || !$from.parent.textContent.endsWith('\n')) return false
  if (!exitCode(state)) return false
  if (dispatch) {
    const after = $from.after()
    const tr = state.tr.insert(after, n.paragraph!.create())
    tr.setSelection(TextSelection.create(tr.doc, after + 1)).delete($from.pos - 1, $from.pos)
    dispatch(tr.scrollIntoView())
  }
  return true
}
const lineBreak: Command = (state, dispatch) => {
  if (inCode(state)) return false
  dispatch?.(state.tr.replaceSelectionWith(n.hardBreak!.create()).scrollIntoView())
  return true
}

/** Turns text between marks, such as **bold**, into marked text. */
function marked(delimiter: string, type: MarkType) {
  const [c] = delimiter
  const d = delimiter.replaceAll('*', '\\*')
  return new InputRule(new RegExp(`(?:^|[^${c}\\w])(${d}[^\\s${c}](?:[^${c}]*[^\\s${c}])?${d})$`), (state, match, start, end) => {
    const from = start + match[0].length - match[1]!.length
    const tr = state.tr.addMark(from, end, type.create())
    if (delimiter.length > 1) tr.delete(end - delimiter.length + 1, end)
    return tr.delete(from, from + delimiter.length).removeStoredMark(type)
  })
}

const rules = inputRules({
  rules: [
    textblockTypeInputRule(/^(#{1,6})\s$/, n.heading!, (match) => ({ level: match[1]!.length })),
    textblockTypeInputRule(/^```$/, n.codeBlock!),
    wrappingInputRule(/^\s*\[ ?\]\s$/, n.taskList!),
    wrappingInputRule(/^\s*[-*]\s$/, n.bulletList!),
    wrappingInputRule(/^(\d{1,9})\.\s$/, n.orderedList!, (match) => ({ extra: match[1] === '1' ? null : startAt(Number(match[1])) }), (match, node) => node.childCount + (startOf(node.attrs.extra ?? {}) ?? 1) === Number(match[1])),
    wrappingInputRule(/^\s*>\s$/, n.blockquote!),
    new InputRule(/^---$/, (state, _match, start, end) => {
      const line = state.doc.resolve(start)
      if (line.parent.type !== n.paragraph || end !== line.end()) return null
      const tr = state.tr.replaceWith(line.before(), line.after(), [n.rule!.create(), n.paragraph!.create()])
      return tr.setSelection(TextSelection.create(tr.doc, line.before() + 2))
    }),
    marked('**', m.strong!),
    marked('*', m.em!),
    marked('~~', m.strike!),
    marked('`', m.code!),
    // An address becomes a link when the word after it starts.
    new InputRule(/(?:^|\s)(https?:\/\/[^\s<>]*[^\s<>.,;:!?'")\]])[.,;:!?'")\]]*\s$/, (state, match, start, end) => {
      const from = start + match[0].indexOf(match[1]!)
      if (state.doc.rangeHasMark(from, end, m.link!)) return null
      return state.tr.addMark(from, from + match[1]!.length, m.link!.create({ href: match[1] })).insertText(' ', end)
    }),
  ],
})

/** Lists, quotes and tables follow the direction of their text, also while it is written. */
const directed = new Set([...lists, n.blockquote!, n.table!, n.macro!])
function findDirections(doc: EditorNode) {
  const found: Decoration[] = []
  doc.descendants((node, pos) => {
    const dir = directed.has(node.type) && textDirection(node.textBetween(0, Math.min(node.content.size, 1000), ' '))
    if (dir) found.push(Decoration.node(pos, pos + node.nodeSize, { dir }))
    return !node.isTextblock
  })
  return DecorationSet.create(doc, found)
}
const directions: Plugin<DecorationSet> = new Plugin<DecorationSet>({
  state: { init: (_, state) => findDirections(state.doc), apply: (tr, now) => (tr.docChanged ? findDirections(tr.doc) : now) },
  props: { decorations: (state) => directions.getState(state) },
})

export const plugins = [
  rules,
  directions,
  history(),
  keymap({
    'Mod-z': undo,
    'Shift-Mod-z': redo,
    'Mod-y': redo,
    'Mod-b': toggleMark(m.strong!),
    'Mod-i': toggleMark(m.em!),
    'Mod-u': toggleMark(m.underline!),
    'Mod-e': toggleMark(m.code!),
    'Mod-]': indent,
    'Mod-[': outdent,
    Backspace: undoInputRule,
    // After the last cell, Tab leaves the editor as it does elsewhere.
    Tab: goToNextCell(1),
    'Shift-Tab': goToNextCell(-1),
    'Shift-Enter': lineBreak,
    'Mod-Enter': chainCommands(exitCode, leaveBlock),
    Enter: chainCommands(leaveCode, splitListItem(n.listItem!), splitListItem(n.taskItem!, { status: 'incomplete' })),
  }),
  dragColumns,
  tableEditing(),
  keymap(baseKeymap),
]

/** Puts a file of the page into the text: a picture, or a link with its name. Code
 * can hold neither, so there it comes after. */
export function addFile(state: EditorState, at: number, name: string, type: string) {
  const resource = { name: 'ri:attachment', attrs: { 'ri:filename': name } }
  const node = isPicture(type)
    ? n.unknownInline!.create({ json: { type: 'image', attrs: { resource } } })
    : schema.text(name, [m.resourceLink!.create({ json: { type: 'resourceLink', attrs: { resource, body: 'plain-text-link-body' } } })])
  const $at = state.doc.resolve(Math.min(at, state.doc.content.size))
  if ($at.parent.inlineContent && !$at.parent.type.spec.code) return state.tr.insert($at.pos, node)
  return state.tr.insert($at.parent.type.spec.code ? $at.after() : $at.pos, n.paragraph!.create(null, node))
}
