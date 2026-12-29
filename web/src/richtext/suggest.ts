import { NodeSelection, TextSelection, type Command, type EditorState } from 'prosemirror-state'
import type { Mark, Node } from './doc'
import { currentLink, inCode } from './commands'
import { schema } from './schema'

export interface Asked { kind: 'page' | 'person'; query: string; from: number; to: number }
/** What someone types to choose a page, after [[, or a person, after @. */
export function asked(state: EditorState): Asked | undefined {
  const { selection } = state
  const { $from, from } = selection
  if (!(selection instanceof TextSelection) || !selection.empty || inCode(state) || !$from.parent.inlineContent) return
  const before = $from.parent.textBetween(Math.max(0, $from.parentOffset - 120), $from.parentOffset, undefined, '\ufffc')
  const page = /\[\[([^[\]\n\ufffc]{0,100})$/.exec(before)
  if (page) return { kind: 'page', query: page[1]!.trim(), from: from - page[0].length, to: from }
  // A name can have several words.
  const person = /(?:^|[\s(\ufffc])(@((?:[\p{L}\p{M}\p{N}'’.-]+(?: |$)){0,3}))$/u.exec(before)
  if (person) return { kind: 'person', query: person[2]!.trim(), from: from - person[1]!.length, to: from }
}

const inLine = (json: Node) => schema.nodes.unknownInline!.create({ json })
/** Puts a link or mention in the place of what was typed. */
export const complete = ({ from, to, kind }: Asked, json: Node): Command => (state, dispatch) => {
  const tr = state.tr.replaceWith(from, to, kind === 'person' ? [inLine(json), schema.text(' ')] : [inLine(json)])
  dispatch?.(tr.scrollIntoView())
  return true
}
/** Links the selected text or the link at the cursor to a page. Without either it
 * puts in a link that shows the title. */
export const linkTo = (json: Node): Command => (state, dispatch) => {
  const { selection, tr } = state
  const link = selection.empty ? currentLink(state) : undefined
  const ranges = link ? [link] : selection.empty || selection instanceof NodeSelection ? [] : selection.ranges.map(({ $from, $to }) => ({ from: $from.pos, to: $to.pos }))
  if (!ranges.length) tr.replaceSelectionWith(inLine(json), false)
  const mark = schema.marks.resourceLink!.create({ json: { ...json, attrs: { ...json.attrs, body: 'plain-text-link-body' } } satisfies Mark })
  for (const range of ranges) tr.removeMark(range.from, range.to, schema.marks.link).removeMark(range.from, range.to, schema.marks.resourceLink).addMark(range.from, range.to, mark)
  dispatch?.(tr.scrollIntoView())
  return true
}
/** Starts a mention, as if someone typed it. */
export const startMention: Command = (state, dispatch) => {
  const { $from } = state.selection
  if (inCode(state) || !$from.parent.inlineContent) return false
  const before = $from.parent.textBetween(0, $from.parentOffset, undefined, '\ufffc')
  dispatch?.(state.tr.insertText(before && !/[\s(]$/.test(before) ? ' @' : '@').scrollIntoView())
  return true
}
