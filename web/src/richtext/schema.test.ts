import { DOMParser } from 'prosemirror-model'
import { EditorState, TextSelection, type Command } from 'prosemirror-state'
import { describe, expect, it } from 'vitest'
import { addRule, asAddress, currentLink, setLink, toggleList, toggleQuote } from './commands'
import { textDirection, type Mark, type Node } from './doc'
import { fromEditor, schema, toEditor } from './schema'

const doc = (...content: Node[]) => ({ type: 'doc' as const, content })
const t = (text: string, ...marks: Mark[]): Node => ({ type: 'text', text, ...(marks.length > 0 && { marks }) })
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
    ['formatting', p(t('a', { type: 'strong' }), t('b', { type: 'em' }), t('c', { type: 'code' }), t('d', { type: 'underline' }), t('e', { type: 'subsup', attrs: { type: 'sub' } }), t('f', { type: 'format', attrs: { name: 's' } }))],
    ['other formatting, twice', p(t('a', { type: 'format', attrs: { name: 'span', storage: { style: 'color: red;' } } }, { type: 'format', attrs: { name: 'small', storage: {} } }))],
    ['attributes', { type: 'paragraph', attrs: storage, content: [t('a')] }],
    ['a heading', { type: 'heading', attrs: { level: 5, ...storage }, content: [t('a')] }],
    ['nested lists', { type: 'bulletList', content: [li(bare(t('a')), { type: 'orderedList', attrs: { storage: { start: '3' } }, content: [li(p(t('b')))] })] }],
    ['tasks', { type: 'taskList', content: [task('7', 'complete', bare(t('a'))), task('9', 'incomplete', p(t('b')))] }],
    ['a task without a number', { type: 'taskList', content: [{ type: 'taskItem', attrs: { status: 'complete' }, content: [p(t('a'))] }] }],
    ['code', { type: 'codeBlock', attrs: { language: 'go', parameters: [{ name: 'title', value: 'x' }] }, content: [t('a\n\nb')] }],
    ['a quote, a line and a line break', { type: 'blockquote', content: [p(t('a'), { type: 'hardBreak' }, t('b')), { type: 'rule' }] }],
    ['a table', { type: 'table', attrs: { columns: '<colgroup><col/></colgroup>', ...storage }, content: [{ type: 'tableRow', content: [{ type: 'tableHeader', attrs: { colspan: 2, ...storage }, content: [bare(t('a'))] }] }, { type: 'tableRow' }] }],
    ['a macro with text', { type: 'macro', attrs: { name: 'acme', rich: true, parameters: [{ name: 'a', value: 'b' }], storage: { 'ac:macro-id': '1' } }, content: [p(t('a'))] }],
    ['a macro without', { type: 'macro', attrs: { name: 'map', parameters: [{ name: 'a', value: 'b' }] } }],
    ['a layout', { type: 'layout', content: [{ type: 'layoutSection', attrs: { columns: 'two_equal' }, content: [{ type: 'layoutColumn', content: [p(t('a'))] }, { type: 'layoutColumn', content: [bare(t('b'))] }] }] }],
    ['links', p(t('a', link('https://example.com')), t('b', { type: 'link', attrs: { href: 'javascript:x', storage: { title: 'y' } } }), t('c', pageLink('plain-text-link-body')))],
    ['things in a line', p(t('a'), { type: 'image', attrs: { alt: 'x', resource: { name: 'ri:url' } }, marks: [{ type: 'strong' }] }, { type: 'emoji', attrs: { name: 'smile' } }, { type: 'inlineStorage', attrs: { name: 'x', source: '<x/>' } })],
    ['what it does not know', { type: 'later', attrs: { a: 1 }, content: [t('b')] }],
    ['a list that is built wrongly', { type: 'bulletList', content: [p(t('a'))] }],
    ['a name that is only ours', { type: 'unknownBlock', attrs: { json: { a: 1 } } }],
  ])('keeps %s', (_name, node) => {
    expect(save(node)).toEqual([node])
    expect(save(p(t('Before')), node, p(t('After')))).toEqual([p(t('Before')), node, p(t('After'))])
  })

  it('keeps empty lines, also at the end', () => {
    expect(save()).toEqual([])
    for (const content of [[p(t('a')), p(), p()], [p()], [{ type: 'rule' }, p()]]) expect(save(...content)).toEqual(content)
  })

  it('keeps pieces of text that were next to each other without a paragraph', () => {
    for (const content of [[bare(t('a')), bare(t('b')), bare(t('c'))], [bare(t('a')), p(t('b')), bare(t('c'))]]) expect(save(...content)).toEqual(content)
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
  const list: Node = { type: 'bulletList', content: [li(bare(t('ab')))] }
  const split: Command = (state, dispatch) => (dispatch?.(state.tr.split(state.selection.from)), true)
  expect(edit([list], 4, 4, split).saved()).toEqual([{ type: 'bulletList', content: [li(bare(t('a')), { ...p(t('b')), attrs: {} })] }])
  expect(edit([list], 3, 3, split).saved()).toEqual([{ type: 'bulletList', content: [li({ type: 'paragraph', attrs: {} }, bare(t('ab')))] }])
})

it('turns a link that holds only plain text into the other kind when it is formatted', () => {
  const bold: Command = (state, dispatch) => (dispatch?.(state.tr.addMark(2, 3, schema.marks.strong!.create())), true)
  const saved = edit([p(t('abc', pageLink('plain-text-link-body')))], 1, 1, bold).saved()
  expect(saved[0]!.content!.map((n) => n.marks!.find((m) => m.type === 'resourceLink'))).toEqual(Array(3).fill(pageLink('link-body')))
})

it('changes one kind of list into another, and gives new tasks a number', () => {
  const bullets = { type: 'bulletList', content: [li(p(t('a'))), li(p(t('b')))] }
  const { bulletList, orderedList, taskList } = schema.nodes
  expect(edit([p(t('a'))], 1, 1, toggleList(bulletList!)).saved()).toEqual([{ type: 'bulletList', content: [li(p(t('a')))] }])
  expect(edit([bullets], 3, 3, toggleList(taskList!)).saved()).toEqual([{ type: 'taskList', content: [task('1', 'incomplete', p(t('a'))), task('2', 'incomplete', p(t('b')))] }])
  expect(edit([bullets], 3, 3, toggleList(taskList!), toggleList(orderedList!), toggleList(bulletList!)).saved()).toEqual([bullets])
  expect(edit([p(t('a'))], 1, 1, toggleList(taskList!), toggleList(taskList!)).saved()).toEqual([p(t('a'))])
  expect(edit([p(t('a'))], 1, 1, toggleQuote, toggleQuote).saved()).toEqual([p(t('a'))])
  expect(edit([p(t('a'))], 1, 1, addRule).saved()).toEqual([p(t('a')), { type: 'rule' }, p()])
})

it('changes, removes and inserts links', () => {
  const linked = [p(t('see '), t('this page', link('https://a.example')), t(' now'))]
  expect(currentLink(edit(linked, 7, 7).state)).toEqual({ href: 'https://a.example', from: 5, to: 14 })
  expect(edit(linked, 7, 7, setLink('https://b.example')).saved()).toEqual([p(t('see '), t('this page', link('https://b.example')), t(' now'))])
  expect(edit(linked, 7, 7, setLink(null)).saved()).toEqual([p(t('see this page now'))])
  expect(edit([p(t('Brakes', pageLink('link-body')))], 2, 2, setLink(null)).saved()).toEqual([p(t('Brakes'))])
  expect(edit([p(t('a '))], 3, 3, setLink('https://b.example')).saved()).toEqual([p(t('a '), t('https://b.example', link('https://b.example')))])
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
  expect(paste('<b style="font-weight:normal"><p><span style="font-weight:700">Bold</span><span style="font-style:italic"> and not</span></p></b>')).toEqual([p(t('Bold', { type: 'strong' }), t(' and not', { type: 'em' }))])
  // Word
  expect(paste('<p class="MsoListParagraph"><span>·<span>&nbsp; </span></span>Pads<o:p></o:p></p>')).toEqual([p(t('·\u00a0 Pads'))])
  // A web page
  expect(paste('<div>One<section>Two</section></div><script>x</script><a href="javascript:x">Three</a>')).toEqual([p(t('One')), p(t('Two')), p(t('Three'))])
  expect(paste('<table><tr><td colspan="2">A</td></tr></table>')).toEqual([{ type: 'table', content: [{ type: 'tableRow', content: [{ type: 'tableCell', attrs: { colspan: 2 }, content: [p(t('A'))] }] }] }])
  expect(paste('<p><img src="https://example.com/a.png" alt="A"><img src="data:x"></p>')).toEqual([p({ type: 'image', attrs: { resource: { name: 'ri:url', attrs: { 'ri:value': 'https://example.com/a.png' } }, alt: 'A' } })])
})
