import { EditorState, TextSelection, type Command } from 'prosemirror-state'
import { describe, expect, it } from 'vitest'
import { mention, ownAddress, pageLink } from '../links/links'
import type { Node } from './doc'
import { fromEditor, toEditor } from './schema'
import { asked, complete, linkTo, startMention } from './suggest'

const guide = pageLink({ id: '7', title: 'Guide', spaceKey: 'WORK', spaceName: 'Workshop' })
const kim = mention('a1', 'Kim')
const line = (text: string): Node => ({ type: 'paragraph', content: [{ type: 'text', text }] })

/** The editor with the cursor after the text, or with a part of it selected. */
function typed(text: string, from = text.length, to = from) {
  const { doc, added } = toEditor({ type: 'doc', content: text ? [line(text)] : [] })!
  let state = EditorState.create({ doc })
  state = state.apply(state.tr.setSelection(TextSelection.create(state.doc, 1 + from, 1 + to)))
  return {
    get state() { return state },
    do(command: Command) {
      command(state, (tr) => (state = state.apply(tr)))
      state.doc.check()
      return fromEditor(state.doc, added).content![0]!.content
    },
  }
}

describe('choosing while typing', () => {
  it.each([
    ['See [[Open ho', 'page', 'Open ho'], ['[[', 'page', ''], ['@', 'person', ''], ['Ask @Kim Li', 'person', 'Kim Li'], ['(@זו', 'person', 'זו'], ['@José', 'person', 'José'],
    ['mail@example', undefined, ''], ['[[Guide]] and', undefined, ''], ['@Kim  came', undefined, ''], ['@one two three four', undefined, ''], ['plain', undefined, ''],
  ])('finds what to look for in %s', (text, kind, query) => {
    const found = asked(typed(text).state)
    expect(found?.kind).toBe(kind)
    expect(found?.query ?? '').toBe(query)
  })
  it('puts it in the place of what was typed', () => {
    const page = typed('See [[Gui')
    expect(page.do(complete(asked(page.state)!, guide))).toEqual([{ type: 'text', text: 'See ' }, guide])
    const person = typed('Ask @K')
    expect(person.do(complete(asked(person.state)!, kim))).toEqual([{ type: 'text', text: 'Ask ' }, kim, { type: 'text', text: ' ' }])
  })
  it('starts from the menu', () => {
    expect(typed('Ask').do(startMention)).toEqual([{ type: 'text', text: 'Ask @' }])
    expect(typed('Ask ').do(startMention)).toEqual([{ type: 'text', text: 'Ask @' }])
  })
})

describe('a link to a page', () => {
  it('goes on the selected text, or shows the title', () => {
    expect(typed('the guide here', 4, 9).do(linkTo(guide))).toEqual([
      { type: 'text', text: 'the ' },
      { type: 'text', text: 'guide', marks: [{ type: 'resourceLink', attrs: { ...guide.attrs, body: 'plain-text-link-body' } }] },
      { type: 'text', text: ' here' },
    ])
    expect(typed('the ').do(linkTo(guide))).toEqual([{ type: 'text', text: 'the ' }, guide])
  })
  it('has an address only if the server said where it leads', () => {
    expect(ownAddress(guide)).toBe('/pages/7')
    expect(ownAddress({ ...guide, attrs: { resource: guide.attrs.resource } })).toBeUndefined()
    expect(ownAddress({ ...guide, attrs: { ...guide.attrs, to: '//example.com' } })).toBeUndefined()
    expect(ownAddress({ type: 'link', attrs: { href: '/pages/7#h-a' } })).toBe('/pages/7#h-a')
    expect(ownAddress({ type: 'link', attrs: { href: 'https://example.com/pages/7' } })).toBeUndefined()
  })
})
