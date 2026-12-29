// Shows a table in the editor, and lets a mouse drag the edges of its columns.
import type { Node as EditorNode } from 'prosemirror-model'
import { Plugin } from 'prosemirror-state'
import { cellAround, TableMap } from 'prosemirror-tables'
import type { EditorView, NodeView } from 'prosemirror-view'
import { narrowest, tableStyle, widest, widthsIn, withWidth } from './widths'

function show(table: HTMLTableElement, widths: number[]) {
  const columns = table.querySelector(':scope > colgroup')!
  while (columns.childElementCount > widths.length) columns.lastElementChild!.remove()
  while (columns.childElementCount < widths.length) columns.append(document.createElement('col'))
  widths.forEach((width, i) => ((columns.children[i] as HTMLElement).style.width = width ? `${width}px` : ''))
  const { width = '', minWidth = '' } = tableStyle(widths.map((w) => (w ? `${w}px` : undefined)))
  Object.assign(table.style, { width, minWidth })
}

export function tableView(node: EditorNode): NodeView {
  const dom = Object.assign(document.createElement('div'), { className: 'page-table' })
  const table = document.createElement('table')
  const contentDOM = document.createElement('tbody')
  table.append(document.createElement('colgroup'), contentDOM)
  dom.append(table)
  show(table, widthsIn(node))
  return {
    dom,
    contentDOM,
    ignoreMutation: (change) => change.type !== 'selection' && !contentDOM.contains(change.target),
    update(now) {
      if (now.type !== node.type) return false
      show(table, widthsIn(now))
      return true
    },
  }
}

/** The column whose end is under the mouse. */
function edgeAt(view: EditorView, event: MouseEvent) {
  const cell = (event.target as Element | null)?.closest?.('td, th')
  if (!view.editable || !cell || !view.dom.contains(cell)) return
  const box = cell.getBoundingClientRect()
  const rtl = getComputedStyle(cell).direction === 'rtl'
  const [toLeft, toRight] = [event.clientX - box.left, box.right - event.clientX]
  const [toStart, toEnd] = rtl ? [toRight, toLeft] : [toLeft, toRight]
  if (toStart > 5 && toEnd > 5) return
  const $cell = cellAround(view.state.doc.resolve(view.posAtDOM(cell, 0)))
  if (!$cell) return
  const start = $cell.start(-1)
  const { left, right } = TableMap.get($cell.node(-1)).findCell($cell.pos - start)
  const col = toEnd <= 5 ? right - 1 : left - 1
  return col < 0 ? undefined : { start, col, rtl, table: cell.closest('table')! }
}

/** The width that a column has on the screen now, whatever cells reach over it. */
function measure(table: HTMLTableElement, col: number) {
  const box = table.querySelector(`:scope > colgroup > col:nth-child(${col + 1})`)!.getBoundingClientRect()
  return Math.round(box.width) || narrowest
}

export const dragColumns = new Plugin({
  props: {
    handleDOMEvents: {
      mousemove(view, event) {
        view.dom.parentElement?.classList.toggle('on-column-edge', !event.buttons && !!edgeAt(view, event))
        return false
      },
      mousedown(view, event) {
        const edge = event.button === 0 && !event.shiftKey ? edgeAt(view, event) : undefined
        if (!edge) return false
        event.preventDefault()
        const { start, col, rtl, table } = edge
        const before = view.state.doc.nodeAt(start - 1)!
        const from = measure(table, col)
        let width = 0
        const drag = (e: MouseEvent) => {
          width = Math.min(widest, Math.max(narrowest, Math.round(from + (rtl ? event.clientX - e.clientX : e.clientX - event.clientX))))
          show(table, widthsIn(before).map((w, i) => (i === col ? width : w)))
        }
        const stop = () => {
          window.removeEventListener('mousemove', drag)
          window.removeEventListener('mouseup', stop)
          view.dom.parentElement?.classList.remove('on-column-edge')
          if (view.isDestroyed || !width) return
          // Something else may have changed the table since.
          if (view.state.doc.content.size < start || view.state.doc.nodeAt(start - 1) !== before) return view.updateState(view.state)
          const tr = view.state.tr
          for (const { pos, attrs } of withWidth(before, col, width)) tr.setNodeMarkup(start + pos, null, attrs)
          view.dispatch(tr)
        }
        window.addEventListener('mousemove', drag)
        window.addEventListener('mouseup', stop)
        return true
      },
    },
  },
})
