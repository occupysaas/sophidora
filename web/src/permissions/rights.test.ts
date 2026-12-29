import { expect, it } from 'vitest'
import { effective, rights } from './rights'

it('counts the rights that come with others', () => {
  expect(effective([])).toEqual([])
  expect(effective(['view'])).toEqual(['view'])
  expect(effective(['comment', 'edit'])).toEqual(['view', 'edit', 'comment'])
  expect(effective(['administer'])).toEqual(rights.map((r) => r.right))
})
