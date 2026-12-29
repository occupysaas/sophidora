import { Fragment, type Node as EditorNode } from 'prosemirror-model'
import { NodeSelection, TextSelection, type Command, type EditorState } from 'prosemirror-state'
import type { Node } from '../doc'
import { place } from '../place'
import { schema } from '../schema'
import { isPanel, layouts, type Layout } from './blocks'

type Attrs = Record<string, unknown>
const { nodes: n } = schema
const line = () => n.paragraph!.create()

/** A macro with text in it. */
export const addFrame = (name: string) => place(n.macro!.create({ extra: { name, rich: true } }, line()))
/** A macro without. */
export const addMacro = (name: string) => place(n.unknownBlock!.create({ json: { type: 'macro', attrs: { name } } }))
/** A Gidora issues JQL search block, stored as a standard Jira macro so Confluence exports work too. */
export const addGidoraIssues = (jql: string, maxIssues: number) => place(n.unknownBlock!.create({
  json: {
    type: 'macro',
    attrs: {
      name: 'jira',
      parameters: [
        { name: 'jqlQuery', value: jql },
        { name: 'maximumIssues', value: String(maxIssues) },
      ],
    },
  },
}))
const column = (content?: Fragment) => n.layoutColumn!.create(null, content?.size ? content : line())
/** Columns can't be inside of anything else. */
export const addColumns: Command = (state, dispatch) =>
  state.selection.$to.depth === 1 && place(n.layout!.create(null, n.layoutSection!.create({ extra: { columns: 'two_equal' } }, [column(), column()])))(state, dispatch)
export const addStatus = (title: string): Command => (state, dispatch) => {
  const { $from } = state.selection
  const status = n.unknownInline!.create({ json: { type: 'inlineMacro', attrs: { name: 'status', parameters: [{ name: 'colour', value: 'Grey' }, { name: 'title', value: title }] } } })
  if (!$from.parent.inlineContent || !$from.parent.canReplaceWith($from.index(), $from.indexAfter(), status.type)) return false
  const tr = state.tr.replaceSelectionWith(status)
  dispatch?.(tr.setSelection(NodeSelection.create(tr.doc, tr.mapping.map(state.selection.from, -1))).scrollIntoView())
  return true
}

export interface Current { kind: 'panel' | 'expand' | 'status' | 'toc' | 'children' | 'gidora' | 'columns' | 'code'; at: number; node: EditorNode; attrs: Attrs }
/** The block that is selected, or the closest one around the cursor. */
export function currentBlock(state: EditorState): Current | undefined {
  const { selection } = state
  if (selection instanceof NodeSelection) {
    const json = selection.node.attrs.json as Node | undefined
    const name = json?.attrs?.name
    if (json?.type === 'inlineMacro' && name === 'status') return { kind: name, at: selection.from, node: selection.node, attrs: json.attrs! }
    if (json?.type === 'macro' && (name === 'toc' || name === 'children')) return { kind: name, at: selection.from, node: selection.node, attrs: json.attrs! }
    if (json?.type === 'macro' && name === 'jira') return { kind: 'gidora', at: selection.from, node: selection.node, attrs: json.attrs! }
  }
  const { $from } = selection
  for (let depth = $from.depth; depth > 0; depth--) {
    const node = $from.node(depth)
    const extra = (node.attrs.extra ?? {}) as Attrs
    const found = (kind: Current['kind'], attrs = extra) => ({ kind, at: $from.before(depth), node, attrs })
    if (node.type === n.codeBlock) return found('code', { language: node.attrs.language })
    if (node.type === n.layoutSection) return found('columns')
    if (node.type === n.macro && isPanel(extra.name)) return found('panel')
    if (node.type === n.macro && extra.name === 'expand') return found('expand')
  }
}

/** Gives the block other settings. The selection stays. */
export const change = ({ at, node, kind }: Current, attrs: Attrs): Command => (state, dispatch) => {
  const { selection } = state
  const [name, value] = kind === 'code' ? ['language', attrs.language || null] : node.attrs.json ? ['json', { ...(node.attrs.json as Node), attrs }] : ['extra', attrs]
  const tr = state.tr.setNodeAttribute(at, name as string, value)
  dispatch?.(selection instanceof NodeSelection ? tr.setSelection(NodeSelection.create(tr.doc, selection.from)) : tr)
  return true
}

/** Changes how many columns there are. What is in one too many goes to the last. */
export const setColumns = ({ at, node }: Current, layout: Layout): Command => (state, dispatch) => {
  const count = layouts[layout]
  const all = node.children.map((c) => c.content)
  const kept = all.slice(0, count)
  const more = all.slice(count).filter((c) => c.childCount > 1 || c.firstChild?.content.size || c.firstChild?.isAtom)
  if (more.length) kept.push(more.reduce((sum, c) => sum.append(c), kept.pop()!))
  while (kept.length < count) kept.push(Fragment.from(line()))
  const columns = kept.map((content, i) => (node.maybeChild(i) ? node.child(i).copy(content) : column(content)))
  const section = n.layoutSection!.create({ extra: { ...node.attrs.extra, columns: layout } }, columns)
  const tr = state.tr.replaceWith(at, at + node.nodeSize, section)
  dispatch?.(tr.setSelection(TextSelection.near(tr.doc.resolve(Math.min(state.selection.from, at + section.nodeSize - 2)), -1)))
  return true
}

/** Takes the block away with all that is in it. */
export const remove = ({ at, node, kind }: Current): Command => (state, dispatch) => {
  let [from, to] = [at, at + node.nodeSize]
  let $from = state.doc.resolve(from)
  // A layout with nothing in it goes, too.
  if (kind === 'columns' && $from.parent.type === n.layout && $from.parent.childCount === 1) {
    ;[from, to] = [$from.before(), $from.after()]
    $from = state.doc.resolve(from)
  }
  const alone = !node.isInline && $from.parent.childCount === 1
  const tr = alone ? state.tr.replaceWith(from, to, line()) : state.tr.delete(from, to)
  dispatch?.(tr.setSelection(TextSelection.near(tr.doc.resolve(Math.min(from, tr.doc.content.size)))).scrollIntoView())
  return true
}
