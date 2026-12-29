import { expect, it } from 'vitest'
import { suggestKey, validKey } from './key'

it.each([
  ['Workshop', 'WORKSHOP'],
  ['Human resources', 'HR'],
  ['Équipe d’été', 'ED'],
  ['Documentation center 2', 'DC2'],
  ['Internationalization', 'INTERNATIO'],
  ['מדריך', ''],
  ['', ''],
])('%s gives %s', (name, key) => {
  expect(suggestKey(name)).toBe(key)
  expect(validKey(key)).toBe(key !== '')
})
