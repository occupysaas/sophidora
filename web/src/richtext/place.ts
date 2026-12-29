import type { Node as EditorNode } from 'prosemirror-model'
import { NodeSelection, TextSelection, type Command } from 'prosemirror-state'
import { schema } from './schema'

const { nodes: n } = schema

/** Puts a block in the place of an empty line, or below the one with the cursor.
 * After it there is always a line to go on writing. */
export const place = (block: EditorNode): Command => (state, dispatch) => {
  const { $to } = state.selection
  if (!$to.parent.isTextblock) return false
  const around = $to.node(-1)
  const [index, after] = [$to.index(-1), $to.indexAfter(-1)]
  const blank = $to.parent.type === n.paragraph && !$to.parent.content.size
  if (!around.canReplaceWith(blank ? index : after, after, block.type)) return false
  const at = blank ? $to.before() : $to.after()
  const tr = state.tr.replaceWith(at, $to.after(), [block, ...(after === around.childCount ? [n.paragraph!.create()] : [])])
  dispatch?.(tr.setSelection(block.isAtom ? NodeSelection.create(tr.doc, at) : TextSelection.near(tr.doc.resolve(at + 1))).scrollIntoView())
  return true
}
