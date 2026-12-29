import { EditorState, NodeSelection, TextSelection, type Command } from 'prosemirror-state'
import { describe, expect, it } from 'vitest'
import { plugins } from '../commands'
import type { Node } from '../doc'
import { fromEditor, toEditor } from '../schema'
import { colourOf, headingsOf, outline, setting, withSetting } from './blocks'
import { addColumns, addFrame, addGidoraIssues, addMacro, addStatus, change, currentBlock, remove, setColumns } from './commands'

const p = (text?: string): Node => ({ type: 'paragraph', ...(text && { content: [{ type: 'text', text }] }) })
const frame = (name: string, ...content: Node[]): Node => ({ type: 'macro', attrs: { name, rich: true }, content })
const columns = (kind: string, ...all: Node[][]): Node => ({ type: 'layout', content: [{ type: 'layoutSection', attrs: { columns: kind }, content: all.map((content) => ({ type: 'layoutColumn', content })) }] })

function open(content: Node[], at?: string) {
  const { doc, added } = toEditor({ type: 'doc', content })!
  let state = EditorState.create({ doc, plugins })
  if (at) doc.descendants((node, pos) => void (node.isText && node.text === at && (state = state.apply(state.tr.setSelection(TextSelection.create(state.doc, pos + 1))))))
  return {
    get state() { return state },
    do(command: Command) {
      const done = command(state, (tr) => (state = state.apply(tr)))
      state.doc.check()
      return done
    },
    get block() { return currentBlock(state)! },
    save: () => fromEditor(state.doc, added).content,
  }
}

describe('blocks in the editor', () => {
  it('come after the line with the cursor, or in place of an empty one', () => {
    const editor = open([p('a'), p('b')], 'a')
    editor.do(addFrame('info'))
    expect(editor.save()).toEqual([p('a'), frame('info', p()), p('b')])
    expect(editor.block.kind).toBe('panel')
    const blank = open([])
    blank.do(addMacro('toc'))
    expect(blank.save()).toEqual([{ type: 'macro', attrs: { name: 'toc' } }])
    expect(blank.state.selection).toBeInstanceOf(NodeSelection)
    expect(blank.block.kind).toBe('toc')
    const issues = open([])
    issues.do(addGidoraIssues('project = DEMO', 15))
    expect(issues.block.kind).toBe('gidora')
    expect(setting(issues.block.attrs, 'jqlQuery')).toBe('project = DEMO')
    expect(setting(issues.block.attrs, 'maximumIssues')).toBe('15')
  })

  it('take settings and keep the others', () => {
    const editor = open([{ type: 'macro', attrs: { name: 'note', rich: true, parameters: [{ name: 'icon', value: 'false' }], storage: { 'ac:macro-id': '1' } }, content: [p('a')] }], 'a')
    editor.do(change(editor.block, withSetting({ ...editor.block.attrs, name: 'tip' }, 'title', 'Mind')))
    expect(editor.save()[0]).toEqual({ type: 'macro', attrs: { name: 'tip', rich: true, parameters: [{ name: 'icon', value: 'false' }, { name: 'title', value: 'Mind' }], storage: { 'ac:macro-id': '1' } }, content: [p('a')] })
    const code = open([{ type: 'codeBlock', attrs: { parameters: [{ name: 'title', value: 'x' }] }, content: [{ type: 'text', text: 'a' }] }], 'a')
    code.do(change(code.block, { language: 'go' }))
    expect(code.save()[0]!.attrs).toEqual({ language: 'go', parameters: [{ name: 'title', value: 'x' }] })
    code.do(change(code.block, { language: '' }))
    expect(code.save()[0]!.attrs).toEqual({ parameters: [{ name: 'title', value: 'x' }] })
  })

  it('have a status within a line, which stays selected', () => {
    const editor = open([p('ab')], 'ab')
    editor.do(addStatus('Status'))
    expect(editor.block.kind).toBe('status')
    editor.do(change(editor.block, withSetting(editor.block.attrs, 'colour', 'Green')))
    expect(editor.block.kind).toBe('status')
    expect(editor.save()[0]!.content!.map((n) => n.text ?? colourOf(n.attrs))).toEqual(['a', 'Green', 'b'])
  })

  it('have columns, which keep all that is in them', () => {
    const editor = open([])
    editor.do(addColumns)
    expect(editor.save()).toEqual([columns('two_equal', [p()], [p()])])
    expect(editor.do(addColumns)).toBe(false)
    const full = open([columns('three_equal', [p('a')], [p('b')], [p('c')])], 'c')
    full.do(setColumns(full.block, 'two_left_sidebar'))
    expect(full.save()).toEqual([columns('two_left_sidebar', [p('a')], [p('b'), p('c')])])
    full.do(setColumns(full.block, 'three_with_sidebars'))
    expect(full.save()).toEqual([columns('three_with_sidebars', [p('a')], [p('b'), p('c')], [p()])])
    full.do(remove(full.block))
    expect(full.save()).toEqual([])
  })

  it('can go, also if they are all there is', () => {
    const editor = open([frame('info', frame('expand', p('a')))], 'a')
    editor.do(remove(editor.block))
    expect(editor.save()).toEqual([frame('info', p())])
    const line = open([p('ab')], 'ab')
    line.do(addStatus('x'))
    line.do(remove(line.block))
    expect(line.save().map((n) => n.type)).toEqual(['paragraph'])
    expect(line.state.doc.textContent).toBe('ab')
  })
})

it('reads and changes settings', () => {
  const attrs = { name: 'x', parameters: [{ name: 'title', value: 'A' }, { name: 'page', source: '<ac:link/>' }] }
  expect(setting(attrs, 'title')).toBe('A')
  expect(withSetting(attrs, 'title', 'A')).toBe(attrs)
  expect(withSetting(attrs, 'title', '')).toEqual({ name: 'x', parameters: [{ name: 'page', source: '<ac:link/>' }] })
  expect(withSetting({ name: 'x', parameters: [{ name: 'title', value: 'A' }] }, 'title', '')).toEqual({ name: 'x' })
  expect([colourOf({ parameters: [{ name: 'colour', value: 'green' }] }), colourOf({ parameters: [{ name: 'colour', value: 'x' }] }), colourOf(undefined)]).toEqual(['Green', 'Grey', 'Grey'])
})

it('finds the headings of a page', () => {
  const heading = (level: number, text: string): Node => ({ type: 'heading', attrs: { level }, content: [{ type: 'text', text }] })
  const headings = [...headingsOf({ type: 'doc', content: [heading(2, 'Parts & prices!'), frame('info', heading(3, 'שעות')), heading(1, 'Parts, prices'), heading(3, ' '), heading(3, 'C')] }).values()]
  expect(headings.map((h) => h.id)).toEqual(['h-parts-prices', 'h-שעות', 'h-parts-prices-2', 'h-c'])
  const short = (all: ReturnType<typeof outline>): unknown => all.map((e) => (e.below.length ? [e.heading.level, short(e.below)] : e.heading.level))
  expect(short(outline(headings, 1, 6))).toEqual([[2, [3]], [1, [3]]])
  expect(short(outline(headings, 1, 2))).toEqual([2, 1])
})
