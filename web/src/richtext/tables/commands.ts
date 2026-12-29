// What the tools for tables do. The work on cells is that of prosemirror-tables.
import type { Command, EditorState } from 'prosemirror-state'
import { TextSelection } from 'prosemirror-state'
import {
  addColumnAfter, addColumnBefore, addRowAfter, addRowBefore, CellSelection, columnIsHeader, deleteColumn, deleteRow, deleteTable, isInTable,
  mergeCells, moveTableColumn, moveTableRow, rowIsHeader, selectedRect, splitCell, toggleHeader,
} from 'prosemirror-tables'
import { schema } from '../schema'
import { widthsIn, withWidth } from './widths'

const { nodes: n } = schema

/** A table with three rows and columns, the first row as its header. It takes the
 * place of an empty line, or goes below the one with the cursor. */
export const addTable: Command = (state, dispatch) => {
  const { $to } = state.selection
  if (isInTable(state) || !$to.parent.isTextblock) return false
  const blank = $to.parent.type === n.paragraph && !$to.parent.content.size
  const around = $to.node(-1)
  const [from, to] = [blank ? $to.index(-1) : $to.indexAfter(-1), $to.indexAfter(-1)]
  if (!around.canReplaceWith(from, to, n.table!)) return false
  const row = (header: boolean) => n.tableRow!.create(null, Array.from({ length: 3 }, () => (header ? n.tableHeader! : n.tableCell!).createAndFill()!))
  // There must be a line to go on writing.
  const last = to === around.childCount
  const at = blank ? $to.before() : $to.after()
  const tr = state.tr.replaceWith(at, $to.after(), [n.table!.create(null, [row(true), row(false), row(false)]), ...(last ? [n.paragraph!.create()] : [])])
  dispatch?.(tr.setSelection(TextSelection.near(tr.doc.resolve(at + 1))).scrollIntoView())
  return true
}

/** Moves the row or column with the cursor by one. */
const move = (kind: 'row' | 'column', by: 1 | -1): Command => (state, dispatch) => {
  if (!isInTable(state)) return false
  const { selection } = state
  const rect = selectedRect(state)
  const [first, end, all] = kind === 'row' ? [rect.top, rect.bottom, rect.map.height] : [rect.left, rect.right, rect.map.width]
  // Several would have to move together.
  if (selection instanceof CellSelection && end - first > 1 && selection.$anchorCell.pos !== selection.$headCell.pos) return false
  const [from, to] = by < 0 ? [first, first - 1] : [end - 1, end]
  if (to < 0 || to >= all) return false
  return (kind === 'row' ? moveTableRow : moveTableColumn)({ from, to })(state, dispatch)
}

/** Sets the width of the selected columns, or lets the text decide with 0. */
export const setWidth = (width: number): Command => (state, dispatch) => {
  if (!isInTable(state)) return false
  const { left, right, tableStart, table } = selectedRect(state)
  const tr = state.tr
  for (let col = left; col < right; col++) for (const { pos, attrs } of withWidth(tr.doc.nodeAt(tableStart - 1) ?? table, col, width)) tr.setNodeMarkup(tableStart + pos, null, attrs)
  dispatch?.(tr)
  return true
}
/** The width of the first selected column, or 0. */
export function currentWidth(state: EditorState) {
  const { left, table } = selectedRect(state)
  return widthsIn(table)[left] ?? 0
}

export const tableCommands = {
  addRowBefore, addRowAfter, moveRowUp: move('row', -1), moveRowDown: move('row', 1), headerRow: toggleHeader('row'), deleteRow,
  addColumnBefore, addColumnAfter, moveColumnBack: move('column', -1), moveColumnOn: move('column', 1), headerColumn: toggleHeader('column'), deleteColumn,
  mergeCells, splitCell, deleteTable,
} satisfies Record<string, Command>
export type TableCommand = keyof typeof tableCommands

/** Whether the table with the cursor has a header row and a header column. */
export function headers(state: EditorState) {
  const { map, table } = selectedRect(state)
  return { row: rowIsHeader(map, table, 0), column: columnIsHeader(map, table, 0) }
}
