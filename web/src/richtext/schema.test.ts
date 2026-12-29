import { DOMParser } from 'prosemirror-model'
import { EditorState, TextSelection, type Command } from 'prosemirror-state'
import { describe, expect, it } from 'vitest'
import { addFile, addRule, asAddress, currentLink, setLink, toggleList, toggleQuote } from './commands'
import { textDirection, type Mark, type Node } from './doc'
import { fromEditor, schema, toEditor } from './schema'

const doc = (...content: Node[]) => ({ type: 'doc' as const, content })
const str = (text: string, ...marks: Mark[]): Node => ({ type: 'text', text, ...(marks.length > 0 && { marks }) })
const p = (...content: Node[]): Node => ({ type: 'paragraph', ...(content.length > 0 && { content }) })
const bare = (...content: Node[]): Node => ({ type: 'paragraph', attrs: { bare: true }, ...(content.length > 0 && { content }) })
const li = (...content: Node[]): Node => ({ type: 'listItem', content })
const task = (id: string, status: string, ...content: Node[]): Node => ({ type: 'taskItem', attrs: { id, status }, content })
const link = (href: string) => ({ type: 'link', attrs: { href } })
const pageLink = (body: string) => ({ type: 'resourceLink', attrs: { body, resource: { name: 'ri:page', attrs: { 'ri:content-title': 'Brakes' } } } })
const storage = { storage: { class: 'x' } }
function save(...content: Node[]) {
  const { doc: opened, added } = toEditor(doc(...content))!
  opened.check()
  return fromEditor(opened, added).content
}

describe('a page that is opened and saved', () => {
  it.each<[string, Node]>([
    ['formatting', p(str('a', { type: 'strong' }), str('b', { type: 'em' }), str('c', { type: 'code' }), str('d', { type: 'underline' }), str('e', { type: 'subsup', attrs: { type: 'sub' } }), str('f', { type: 'format', attrs: { name: 's' } }))],
    ['other formatting, twice', p(str('a', { type: 'format', attrs: { name: 'span', storage: { style: 'color: red;' } } }, { type: 'format', attrs: { name: 'small', storage: {} } }))],
    ['the text of a comment', p(str('a '), str('b', { type: 'comment', attrs: { ref: 'x' } }), str('c', { type: 'comment', attrs: { ref: 'x' } }, { type: 'comment', attrs: { ref: 'y' } }))],
    ['attributes', { type: 'paragraph', attrs: storage, content: [str('a')] }],
    ['a heading', { type: 'heading', attrs: { level: 5, ...storage }, content: [str('a')] }],
    ['nested lists', { type: 'bulletList', content: [li(bare(str('a')), { type: 'orderedList', attrs: { storage: { start: '3' } }, content: [li(p(str('b')))] })] }],
    ['tasks', { type: 'taskList', content: [task('7', 'complete', bare(str('a'))), task('9', 'incomplete', p(str('b')))] }],
    ['a task without a number', { type: 'taskList', content: [{ type: 'taskItem', attrs: { status: 'complete' }, content: [p(str('a'))] }] }],
    ['code', { type: 'codeBlock', attrs: { language: 'go', parameters: [{ name: 'title', value: 'x' }] }, content: [str('a\n\nb')] }],
    ['a quote, a line and a line break', { type: 'blockquote', content: [p(str('a'), { type: 'hardBreak' }, str('b')), { type: 'rule' }] }],
    ['a table', { type: 'table', attrs: { columns: '<colgroup><col/></colgroup>', ...storage }, content: [{ type: 'tableRow', content: [{ type: 'tableHeader', attrs: { colspan: 2, ...storage }, content: [bare(str('a'))] }] }, { type: 'tableRow' }] }],
    ['a macro with text', { type: 'macro', attrs: { name: 'acme', rich: true, parameters: [{ name: 'a', value: 'b' }], storage: { 'ac:macro-id': '1' } }, content: [p(str('a'))] }],
    ['a macro without', { type: 'macro', attrs: { name: 'map', parameters: [{ name: 'a', value: 'b' }] } }],
    ['a layout', { type: 'layout', content: [{ type: 'layoutSection', attrs: { columns: 'two_equal' }, content: [{ type: 'layoutColumn', content: [p(str('a'))] }, { type: 'layoutColumn', content: [bare(str('b'))] }] }] }],
    ['links', p(str('a', link('https://example.com')), str('b', { type: 'link', attrs: { href: 'javascript:x', storage: { title: 'y' } } }), str('c', pageLink('plain-text-link-body')))],
    ['things in a line', p(str('a'), { type: 'image', attrs: { alt: 'x', resource: { name: 'ri:url' } }, marks: [{ type: 'strong' }] }, { type: 'emoji', attrs: { name: 'smile' } }, { type: 'inlineStorage', attrs: { name: 'x', source: '<x/>' } })],
    ['what it does not know', { type: 'later', attrs: { a: 1 }, content: [str('b')] }],
    ['a list that is built wrongly', { type: 'bulletList', content: [p(str('a'))] }],
    ['a name that is only ours', { type: 'unknownBlock', attrs: { json: { a: 1 } } }],
  ])('keeps %s', (_name, node) => {
    expect(save(node)).toEqual([node])
    expect(save(p(str('Before')), node, p(str('After')))).toEqual([p(str('Before')), node, p(str('After'))])
  })

  it('keeps empty lines, also at the end', () => {
    expect(save()).toEqual([])
    for (const content of [[p(str('a')), p(), p()], [p()], [{ type: 'rule' }, p()]]) expect(save(...content)).toEqual(content)
  })

  it('keeps pieces of text that were next to each other without a paragraph', () => {
    for (const content of [[bare(str('a')), bare(str('b')), bare(str('c'))], [bare(str('a')), p(str('b')), bare(str('c'))]]) expect(save(...content)).toEqual(content)
  })

  it('is refused if it could not be read', () => {
    expect(toEditor(doc({ type: 'storage', attrs: { name: 'page', source: '<p>' } }))).toBeNull()
  })
})

/** A state with the text from `from` to `to` selected, after these commands. */
function edit(content: Node[], from: number, to: number, ...commands: Command[]) {
  const { doc: opened, added } = toEditor(doc(...content))!
  let state = EditorState.create({ doc: opened })
  state = state.apply(state.tr.setSelection(TextSelection.create(state.doc, from, to)))
  for (const command of commands) expect(command(state, (tr) => (state = state.apply(tr)))).toBe(true)
  state.doc.check()
  return { state, saved: () => fromEditor(state.doc, added).content }
}

it('never lets two lines without a paragraph run into each other', () => {
  const list: Node = { type: 'bulletList', content: [li(bare(str('ab')))] }
  const split: Command = (state, dispatch) => (dispatch?.(state.tr.split(state.selection.from)), true)
  expect(edit([list], 4, 4, split).saved()).toEqual([{ type: 'bulletList', content: [li(bare(str('a')), { ...p(str('b')), attrs: {} })] }])
  expect(edit([list], 3, 3, split).saved()).toEqual([{ type: 'bulletList', content: [li({ type: 'paragraph', attrs: {} }, bare(str('ab')))] }])
})

it('turns a link that holds only plain text into the other kind when it is formatted', () => {
  const bold: Command = (state, dispatch) => (dispatch?.(state.tr.addMark(2, 3, schema.marks.strong!.create())), true)
  const saved = edit([p(str('abc', pageLink('plain-text-link-body')))], 1, 1, bold).saved()
  expect(saved[0]!.content!.map((n) => n.marks!.find((m) => m.type === 'resourceLink'))).toEqual(Array(3).fill(pageLink('link-body')))
})

it('changes one kind of list into another, and gives new tasks a number', () => {
  const bullets = { type: 'bulletList', content: [li(p(str('a'))), li(p(str('b')))] }
  const { bulletList, orderedList, taskList } = schema.nodes
  expect(edit([p(str('a'))], 1, 1, toggleList(bulletList!)).saved()).toEqual([{ type: 'bulletList', content: [li(p(str('a')))] }])
  expect(edit([bullets], 3, 3, toggleList(taskList!)).saved()).toEqual([{ type: 'taskList', content: [task('1', 'incomplete', p(str('a'))), task('2', 'incomplete', p(str('b')))] }])
  expect(edit([bullets], 3, 3, toggleList(taskList!), toggleList(orderedList!), toggleList(bulletList!)).saved()).toEqual([bullets])
  expect(edit([p(str('a'))], 1, 1, toggleList(taskList!), toggleList(taskList!)).saved()).toEqual([p(str('a'))])
  expect(edit([p(str('a'))], 1, 1, toggleQuote, toggleQuote).saved()).toEqual([p(str('a'))])
  expect(edit([p(str('a'))], 1, 1, addRule).saved()).toEqual([p(str('a')), { type: 'rule' }, p()])
})

it('changes, removes and inserts links', () => {
  const linked = [p(str('see '), str('this page', link('https://a.example')), str(' now'))]
  expect(currentLink(edit(linked, 7, 7).state)).toEqual({ href: 'https://a.example', from: 5, to: 14 })
  expect(edit(linked, 7, 7, setLink('https://b.example')).saved()).toEqual([p(str('see '), str('this page', link('https://b.example')), str(' now'))])
  expect(edit(linked, 7, 7, setLink(null)).saved()).toEqual([p(str('see this page now'))])
  expect(edit([p(str('Brakes', pageLink('link-body')))], 2, 2, setLink(null)).saved()).toEqual([p(str('Brakes'))])
  expect(edit([p(str('a '))], 3, 3, setLink('https://b.example')).saved()).toEqual([p(str('a '), str('https://b.example', link('https://b.example')))])
})

it('completes addresses, and refuses what is not one', () => {
  expect(asAddress('example.com/a?b')).toBe('https://example.com/a?b')
  expect(asAddress('ada@example.com')).toBe('mailto:ada@example.com')
  for (const wrong of ['', 'word', 'two words.com', 'javascript:alert(1.2)', '//example.com']) expect(asAddress(wrong), wrong).toBeUndefined()
})

it('takes the direction from the first letter', () => {
  expect(['1. שלום a', '(a) שלום', '12', 'مرحبا'].map(textDirection)).toEqual(['rtl', 'ltr', undefined, 'rtl'])
})

it('takes text from office programs and web pages', () => {
  const paste = (html: string) => {
    const dom = document.createElement('div')
    dom.innerHTML = html
    return fromEditor(DOMParser.fromSchema(schema).parse(dom), false).content
  }
  // Google Docs
  expect(paste('<b style="font-weight:normal"><p><span style="font-weight:700">Bold</span><span style="font-style:italic"> and not</span></p></b>')).toEqual([p(str('Bold', { type: 'strong' }), str(' and not', { type: 'em' }))])
  // Word
  expect(paste('<p class="MsoListParagraph"><span>·<span>&nbsp; </span></span>Pads<o:p></o:p></p>')).toEqual([p(str('·\u00a0 Pads'))])
  // A web page
  expect(paste('<div>One<section>Two</section></div><script>x</script><a href="javascript:x">Three</a>')).toEqual([p(str('One')), p(str('Two')), p(str('Three'))])
  expect(paste('<table><tr><td colspan="2">A</td></tr></table>')).toEqual([{ type: 'table', content: [{ type: 'tableRow', content: [{ type: 'tableCell', attrs: { colspan: 2 }, content: [p(str('A'))] }] }] }])
  expect(paste('<p><img src="https://example.com/a.png" alt="A"><img src="data:x"></p>')).toEqual([p({ type: 'image', attrs: { resource: { name: 'ri:url', attrs: { 'ri:value': 'https://example.com/a.png' } }, alt: 'A' } })])
})

it('puts a picture into a line, and a file after code', () => {
  const resource = (name: string) => ({ name: 'ri:attachment', attrs: { 'ri:filename': name } })
  const add = (node: Node, name: string, type: string) => {
    const state = EditorState.create({ doc: toEditor(doc(node))!.doc })
    return fromEditor(addFile(state, 2, name, type).doc, false).content
  }
  expect(add(p(str('ab')), 'x.png', 'image/png')).toEqual([p(str('a'), { type: 'image', attrs: { resource: resource('x.png') } }, str('b'))])
  const code = { type: 'codeBlock', content: [str('ab')] }
  expect(add(code, 'x.pdf', 'application/pdf')).toEqual([code, p(str('x.pdf', { type: 'resourceLink', attrs: { resource: resource('x.pdf'), body: 'plain-text-link-body' } }))])
})
