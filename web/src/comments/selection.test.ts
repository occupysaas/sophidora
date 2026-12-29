import { expect, it } from 'vitest'
import type { Node } from '../richtext/doc'
import { linesOf, selected } from './selection'

const text = (value: string): Node => ({ type: 'text', text: value })
const p = (...content: Node[]): Node => ({ type: 'paragraph', content })
const doc = { type: 'doc' as const, content: [
  { type: 'heading', content: [text('aaa')] },
  { type: 'bulletList', content: [{ type: 'listItem', content: [p(text('one '), { type: 'image' }, text('a'), { type: 'hardBreak' }, text('two'))] }] },
  { type: 'codeBlock', content: [text('a')] },
  p(text('aa b')),
] }

it('counts a text in all lines, also where it overlaps itself, but not in code', () => {
  expect(linesOf(doc)).toHaveLength(3)
  expect(selected(doc, 0, 1, 3)).toEqual({ text: 'aa', index: 1, count: 3 })
  expect(selected(doc, 2, 0, 2)).toEqual({ text: 'aa', index: 2, count: 3 })
  expect(selected(doc, 1, 5, 6)).toEqual({ text: 'a', index: 3, count: 6 })
})

it('has one character for a picture and for a line break, and no space around it', () => {
  expect(selected(doc, 1, 3, 10)).toEqual({ text: '\ufffca\ntwo', index: 0, count: 1 })
  expect(selected(doc, 2, 2, 3)).toBeUndefined()
  expect(selected(doc, 2, 2, 2)).toBeUndefined()
  expect(selected(doc, 9, 0, 1)).toBeUndefined()
})
