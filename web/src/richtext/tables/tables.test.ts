import { EditorState, TextSelection, type Command } from 'prosemirror-state'
import { CellSelection } from 'prosemirror-tables'
import { describe, expect, it } from 'vitest'
import { plugins, setLink } from '../commands'
import type { Node } from '../doc'
import { fromEditor, schema, toEditor } from '../schema'
import { addTable, currentWidth, headers, setWidth, tableCommands as run } from './commands'
import { readWidths, tableStyle } from './widths'

const text = (value: string): Node => ({ type: 'paragraph', content: [{ type: 'text', text: value }] })
const cell = (value: string, attrs?: Node['attrs']): Node => ({ type: 'tableCell', ...(attrs && { attrs }), content: [text(value)] })
const table = (rows: (string | Node)[][], columns?: string): Node => ({
  type: 'table',
  ...(columns && { attrs: { columns } }),
  content: rows.map((row) => ({ type: 'tableRow', content: row.map((c) => (typeof c === 'string' ? cell(c) : c)) })),
})
const cols = (...widths: string[]) => `<colgroup>${widths.map((w) => (w ? `<col style="width: ${w};"/>` : '<col/>')).join('')}</colgroup>`

function find(state: EditorState, value: string) {
  let at = -1
  state.doc.descendants((node, pos) => void (node.isText && node.text === value && (at = pos)))
  return at
}
function open(node: Node, at: string, to?: string) {
  const { doc, added } = toEditor({ type: 'doc', content: [node] })!
  doc.check()
  let state = EditorState.create({ doc, plugins })
  const cellOf = (value: string) => state.doc.resolve(find(state, value)).before(-1)
  const selection = to === undefined ? TextSelection.create(doc, find(state, at)) : CellSelection.create(doc, cellOf(at), cellOf(to))
  state = state.apply(state.tr.setSelection(selection))
  return {
    get state() { return state },
    do(command: Command) {
      const done = command(state, (tr) => (state = state.apply(tr)))
      state.doc.check()
      return done
    },
    save: () => fromEditor(state.doc, added).content[0]!,
  }
}
/** The table in short: cells with | between them, and = after a header. */
const short = (node: Node) => node.content!.map((row) => (row.content ?? []).map((c) => (c.content ?? []).map((p) => p.content?.[0]?.text ?? '').join('+') + (c.type === 'tableHeader' ? '=' : '')).join('|')).join(' / ')
const abc = [['a', 'b', 'c'], ['d', 'e', 'f'], ['g', 'h', 'i']]

describe('a table', () => {
  it.each<[string, Command, string]>([
    ['a row above', run.addRowBefore, 'a|b|c / || / d|e|f / g|h|i'],
    ['a row below', run.addRowAfter, 'a|b|c / d|e|f / || / g|h|i'],
    ['a row less', run.deleteRow, 'a|b|c / g|h|i'],
    ['its row up', run.moveRowUp, 'd|e|f / a|b|c / g|h|i'],
    ['its row down', run.moveRowDown, 'a|b|c / g|h|i / d|e|f'],
    ['a column before', run.addColumnBefore, 'a||b|c / d||e|f / g||h|i'],
    ['a column after', run.addColumnAfter, 'a|b||c / d|e||f / g|h||i'],
    ['a column less', run.deleteColumn, 'a|c / d|f / g|i'],
    ['its column back', run.moveColumnBack, 'b|a|c / e|d|f / h|g|i'],
    ['its column on', run.moveColumnOn, 'a|c|b / d|f|e / g|i|h'],
    ['a header row', run.headerRow, 'a=|b=|c= / d|e|f / g|h|i'],
    ['a header column', run.headerColumn, 'a=|b|c / d=|e|f / g=|h|i'],
  ])('gets %s', (_name, command, want) => {
    const editor = open(table(abc), 'e')
    expect(editor.do(command)).toBe(true)
    expect(short(editor.save())).toBe(want)
  })

  it('takes a header away again', () => {
    const editor = open(table(abc), 'e')
    editor.do(run.headerRow)
    expect(headers(editor.state)).toEqual({ row: true, column: false })
    editor.do(run.headerRow)
    expect(editor.save()).toEqual(table(abc))
  })

  it('merges and splits cells, and keeps their text', () => {
    const editor = open(table(abc), 'a', 'e')
    expect(editor.do(run.mergeCells)).toBe(true)
    const merged = editor.save()
    expect(short(merged)).toBe('a+b+d+e|c / f / g|h|i')
    expect(merged.content![0]!.content![0]!.attrs).toEqual({ colspan: 2, rowspan: 2 })
    editor.do(run.splitCell)
    expect(short(editor.save())).toBe('a+b+d+e||c / ||f / g|h|i')
  })

  it('moves only one row or column at a time', () => {
    const editor = open(table(abc), 'a', 'e')
    for (const command of [run.moveRowDown, run.moveColumnOn]) expect(editor.do(command)).toBe(false)
    expect(open(table(abc), 'a').do(run.moveRowUp)).toBe(false)
    expect(open(table(abc), 'i').do(run.moveRowDown)).toBe(false)
  })

  it('links the selected cells and no others', () => {
    const editor = open(table(abc), 'a', 'd')
    editor.do(setLink('https://example.com'))
    const linked: string[] = []
    editor.state.doc.descendants((node) => void (node.marks.length && linked.push(node.text!)))
    expect(linked).toEqual(['a', 'd'])
  })

  it('can be added, but not in another', () => {
    const { doc, added } = toEditor({ type: 'doc', content: [text('x')] })!
    let state = EditorState.create({ doc, plugins, selection: TextSelection.create(doc, 2) })
    addTable(state, (tr) => (state = state.apply(tr)))
    state.doc.check()
    expect(state.selection.$from.node(-1).type).toBe(schema.nodes.tableHeader)
    expect(addTable(state)).toBe(false)
    expect(fromEditor(state.doc, added).content.map((n) => n.type)).toEqual(['paragraph', 'table', 'paragraph'])
  })
})

describe('column widths', () => {
  it('are read however a page has them', () => {
    expect(readWidths(cols('120.0px', '', '30%'))).toEqual(['120px', undefined, '30%'])
    expect(readWidths('<colgroup><col width="80"/><col span="2" style="min-width: 5px; width:90px"/><col style="max-width: 9px"></col></colgroup>')).toEqual(['80px', '90px', '90px', undefined])
    expect(readWidths(undefined)).toEqual([])
    expect(tableStyle(['100px', '50px'])).toEqual({ width: '150px' })
    expect(tableStyle(['100px', undefined])).toEqual({ minWidth: '148px' })
    expect(tableStyle(['30%', undefined])).toEqual({})
  })

  it('stay as they were written if nothing changes them', () => {
    for (const columns of [cols('120.4px', '30%', ''), '<colgroup class="x"><col/></colgroup>']) {
      const node = table(abc, columns)
      expect(open(node, 'a').save()).toEqual(node)
    }
  })

  it('and spans of 1 stay', () => {
    const node = table([[cell('a', { colspan: 1 }), 'b']])
    expect(open(node, 'b').save()).toEqual(node)
  })

  it('go with their columns', () => {
    const node = () => open(table(abc, cols('100px', '200px', '')), 'e')
    for (const [command, want] of [
      [run.moveColumnBack, cols('200px', '100px', '')],
      [run.addColumnAfter, cols('100px', '200px', '', '')],
      [run.deleteColumn, cols('100px', '')],
      [setWidth(60), cols('100px', '60px', '')],
      [setWidth(0), cols('100px', '', '')],
    ] as const) {
      const editor = node()
      expect(currentWidth(editor.state)).toBe(200)
      editor.do(command)
      expect(editor.save().attrs?.columns).toBe(want)
    }
  })

  it('work with cells over several columns', () => {
    const node = table([[cell('a', { colspan: 2 }), 'b'], ['c', 'd', 'e']], cols('100px', '200px', '300px'))
    const editor = open(node, 'd')
    expect(editor.save()).toEqual(node)
    editor.do(setWidth(70))
    expect(editor.save().attrs?.columns).toBe(cols('100px', '70px', '300px'))
    editor.do(setWidth(0))
    expect(editor.save().attrs?.columns).toBe(cols('100px', '', '300px'))
  })

  it('are gone when none is left', () => {
    const editor = open(table([['a', 'b']], cols('', '90px')), 'b')
    editor.do(run.deleteColumn)
    expect(editor.save()).toEqual(table([['a']]))
  })
})

it('keeps a table that is too large to edit', () => {
  const node = table([[cell('a', { colspan: 5000 })]])
  const { doc, added } = toEditor({ type: 'doc', content: [node] })!
  expect(doc.firstChild!.type.name).toBe('unknownBlock')
  expect(fromEditor(doc, added).content).toEqual([node])
})
