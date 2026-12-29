import { expect, it } from 'vitest'
import { fromEditor, toEditor } from '../richtext/schema'
import { builtIn, builtInText, withoutComments } from './templates'

it.each(builtIn)('has a text that the editor takes: %s', (name) => {
  const doc = builtInText(name, (key) => key)
  const start = toEditor(doc)!
  expect(start).toBeTruthy()
  expect(fromEditor(start.doc, start.added).content).toHaveLength(doc.content.length)
})

it('leaves out marks of comments and nothing else', () => {
  const bold = { type: 'b' }
  const doc = { type: 'doc' as const, content: [{ type: 'paragraph', content: [{ type: 'text', text: 'a', marks: [{ type: 'comment', attrs: { ref: '1' } }, bold] }, { type: 'text', text: 'b' }] }] }
  expect(withoutComments(doc)).toEqual({ type: 'doc', content: [{ type: 'paragraph', content: [{ type: 'text', text: 'a', marks: [bold] }, { type: 'text', text: 'b' }] }] })
})
