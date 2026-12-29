// Column widths. A page has them in one element before the rows, as HTML does.
// The editor has them in the cells, where its table commands move them along.
import type { Node as EditorNode } from 'prosemirror-model'
import { TableMap } from 'prosemirror-tables'

export const narrowest = 48
export const widest = 2000
/** A width as CSS has it, such as 120px or 30%. */
type Width = string | undefined

/** The widths in a page's `columns`. */
export function readWidths(columns: unknown): Width[] {
  if (typeof columns !== 'string') return []
  return [...columns.matchAll(/<col(?=[\s/>])([^>]*)>/gi)].flatMap(([, attrs = '']) => {
    const [, size, unit = 'px'] = /(?<![-\w])width\s*:\s*(\d+(?:\.\d+)?)(px|%)/i.exec(attrs) ?? /(?<![-\w])width\s*=\s*["']?(\d+(?:\.\d+)?)(px|%)?["'\s/]/i.exec(attrs) ?? []
    const width = Number(size) > 0 ? Number(size) + unit.toLowerCase() : undefined
    const span = Number(/(?<![-\w])span\s*=\s*["']?(\d+)/i.exec(attrs)?.[1] ?? 1)
    return Array<Width>(Math.min(100, Math.max(1, span))).fill(width)
  })
}
/** Whole pixels, or 0 for a column that has none. */
export const pixels = (width: Width) => (width?.endsWith('px') ? Math.min(widest, Math.round(parseFloat(width))) : 0)
export const writeWidths = (widths: number[]) => `<colgroup>${widths.map((w) => (w ? `<col style="width: ${w}px;"/>` : '<col/>')).join('')}</colgroup>`

/** How wide the whole table is, so that columns don't shrink to fit into the page. */
export function tableStyle(widths: Width[]) {
  const all = widths.map(pixels)
  if (!all.some(Boolean)) return {}
  const sum = all.reduce((total, w) => total + (w || narrowest), 0) + 'px'
  return all.every(Boolean) ? { width: sum } : { minWidth: sum }
}

/** The widths that the cells of a table have. */
export function widthsIn(table: EditorNode): number[] {
  const map = TableMap.get(table)
  const widths = Array<number>(map.width).fill(0)
  map.map.forEach((pos, i) => {
    const col = i % map.width
    widths[col] ||= (table.nodeAt(pos)?.attrs.colwidth as number[] | null)?.[col - map.colCount(pos)] ?? 0
  })
  return widths
}

/** The attributes of each cell in a column, with this width. */
export function withWidth(table: EditorNode, col: number, width: number) {
  const map = TableMap.get(table)
  const cells = new Set(Array.from({ length: map.height }, (_, row) => map.map[row * map.width + col]!))
  return [...cells].map((pos) => {
    const { attrs } = table.nodeAt(pos)!
    const colwidth = [...(attrs.colwidth ?? Array<number>(attrs.colspan).fill(0))]
    colwidth[col - map.colCount(pos)] = width
    return { pos, attrs: { ...attrs, colwidth: colwidth.some(Boolean) ? colwidth : null } }
  })
}
