import { expect, it } from 'vitest'
import { useCursorList, type Part } from './cursorList'

const parts: Record<string, Part<string>> = {
  '': { results: ['a'], _links: { next: '/list?cursor=2&limit=1' } },
  2: { results: ['b'], _links: { next: '/list?cursor=3' } },
  3: { results: ['c'], _links: {} },
}

it('goes through the parts and back', async () => {
  const list = useCursorList(async (cursor) => parts[cursor ?? ''])
  const at = () => [list.items[0], list.hasPrevious, list.hasNext]
  await list.restart()
  expect(at()).toEqual(['a', false, true])
  await list.next()
  await list.next()
  expect(at()).toEqual(['c', true, false])
  await list.previous()
  expect(at()).toEqual(['b', true, true])
  await list.reload()
  expect(at()).toEqual(['b', true, true])
})

it('says when loading failed, and ignores a late answer', async () => {
  let finish!: (part: Part<string>) => void
  const answers = [new Promise<Part<string>>((resolve) => (finish = resolve)), Promise.resolve(parts[3]), Promise.reject(new Error())]
  const list = useCursorList(() => answers.shift()!)
  const slow = list.restart()
  await list.restart()
  finish(parts['']!)
  await slow
  expect(list.items).toEqual(['c'])
  await list.reload()
  expect(list.state).toBe('failed')
})
