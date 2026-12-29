import { expect, it } from 'vitest'
import { asLabel } from './labels'

it.each([
  ['  How to ', 'how-to'],
  ['a,b:c', 'a-b-c'],
  ['Größe_2', 'größe_2'],
  ['תווית', 'תווית'],
  [' ', ''],
])('makes a label of %j', (text, label) => expect(asLabel(text)).toBe(label))
