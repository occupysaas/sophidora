import { expect, it } from 'vitest'
import { compare, shorten } from './compare'

const text = (value: string, ...marks: string[]) => ({ type: 'text', text: value, ...(marks.length && { marks: marks.map((type) => ({ type })) }) })
const p = (value: string, ...marks: string[]) => ({ type: 'paragraph', content: [text(value, ...marks)] })
const doc = (...content: object[]) => ({ type: 'doc' as const, content: content as { type: string }[] })
const cell = (value: string) => ({ type: 'tableCell', content: [p(value)] })
const list = (type: string, ...items: string[]) => ({ type, content: items.map((i) => ({ type: 'listItem', content: [p(i)] })) })

it('marks the words that changed, and lines that are new or gone', () => {
  expect(compare(doc(p('One'), p('Check the old pads'), p('Gone entirely')), doc(p('One'), p('Check the new pads'), p('Something else')))).toEqual([
    { type: 'same', text: 'One' },
    { type: 'changed', formatting: false, pieces: [{ type: 'same', text: 'Check the ' }, { type: 'removed', text: 'old' }, { type: 'added', text: 'new' }, { type: 'same', text: ' pads' }] },
    { type: 'removed', text: 'Gone entirely' },
    { type: 'added', text: 'Something else' },
  ])
})

it('finds a line that moved down because of a new one', () => {
  expect(compare(doc(p('A'), p('B')), doc(p('New'), p('A'), p('B'))).map((c) => c.type)).toEqual(['added', 'same', 'same'])
  expect(compare(doc(p('Check the pads')), doc(p('New'), p('Check all the pads'))).map((c) => c.type)).toEqual(['added', 'changed'])
})

it('says so when only the formatting, the kind of list or a setting changed', () => {
  expect(compare(doc(p('A')), doc(p('A', 'strong')))).toEqual([{ type: 'changed', formatting: true, pieces: [{ type: 'same', text: 'A' }] }])
  expect(compare(doc(list('bulletList', 'A')), doc(list('orderedList', 'A')))).toMatchObject([{ type: 'changed', formatting: true }])
  const map = (value: string) => ({ type: 'macro', attrs: { name: 'map', parameters: [{ name: 'at', value }] } })
  expect(JSON.stringify(compare(doc(map('Lisbon')), doc(map('Porto'))))).toMatch(/Lisbon.*Porto/)
})

it('compares tables row by row', () => {
  const table = (...rows: string[][]) => ({ type: 'table', content: rows.map((r) => ({ type: 'tableRow', content: r.map(cell) })) })
  expect(compare(doc(table(['Pad', '12'], ['Disc', '30'])), doc(table(['Pad', '12'], ['Disc', '35'])))).toEqual([
    { type: 'same', text: 'Pad | 12' },
    { type: 'changed', formatting: false, pieces: [{ type: 'same', text: 'Disc | ' }, { type: 'removed', text: '30' }, { type: 'added', text: '35' }] },
  ])
})

it('never says that different pages are the same, and handles long ones', () => {
  const many = (word: string) => doc(...Array.from({ length: 3000 }, (_, i) => p(`${word} ${i}`)))
  expect(compare(many('a'), many('b')).some((c) => c.type === 'same')).toBe(false)
  expect(compare(many('a'), many('a')).every((c) => c.type === 'same')).toBe(true)
  expect(compare(doc(), doc())).toEqual([])
  expect(compare(doc(), doc(p('')))).toEqual([{ type: 'added', text: '' }])
})

it('leaves out what stayed far from a change', () => {
  const same = { type: 'same' as const, text: 'x' }
  const added = { type: 'added' as const, text: 'y' }
  expect(shorten([same, same, same, added, same, same])).toEqual([2, same, added, same, 1])
  expect(shorten([])).toEqual([])
})

it('does not take a comment on a text for a change', () => {
  const marked = { type: 'paragraph', content: [{ type: 'text', text: 'Check ' }, { type: 'text', text: 'the pads', marks: [{ type: 'comment', attrs: { ref: 'x' } }] }, { type: 'text', text: '.' }] }
  expect(compare(doc(marked), doc(p('Check the pads.')))).toEqual([{ type: 'same', text: 'Check the pads.' }])
})

it('names what links and pictures lead to', () => {
  const to = (type: string, name: string, attrs: object, more = {}) => ({ type: 'paragraph', content: [{ type, attrs: { resource: { name, attrs }, ...more } }] })
  const shown = (node: object) => compare(doc(), doc(node)).map((c) => 'text' in c && c.text)
  expect(shown(to('resourceLink', 'ri:page', { 'ri:content-title': 'Brake pads' }))).toEqual(['Brake pads'])
  expect(shown(to('resourceLink', 'ri:user', { 'ri:account-id': 'x' }, { toName: 'Mei' }))).toEqual(['@Mei'])
  expect(shown(to('resourceLink', 'ri:user', { 'ri:account-id': 'x' }))).toEqual(['@?'])
  expect(shown(to('image', 'ri:attachment', { 'ri:filename': 'pads.png' }))).toEqual(['[pads.png]'])
})
