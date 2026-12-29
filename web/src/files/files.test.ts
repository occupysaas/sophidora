import { afterEach, expect, it, vi } from 'vitest'
import { fileUrl, freeName, sizeText } from './files'

afterEach(() => vi.unstubAllGlobals())

it('writes sizes in the language of the reader', () => {
  expect([0, 1, 1023, 1024, 1536, 5 * 1024 ** 2, 3 * 1024 ** 4].map((n) => sizeText(n, 'en'))).toEqual(['0 bytes', '1 byte', '1,023 bytes', '1 kB', '1.5 kB', '5 MB', '3,072 GB'])
  expect(sizeText(1536, 'de')).toBe('1,5 kB')
})

it('keeps every character of a name in the address', () => {
  expect(new URL(fileUrl('7', 'a&b #1+ü.png', 'large'), 'http://x').searchParams.get('name')).toBe('a&b #1+ü.png')
})

it('finds a name that no file on the page has', async () => {
  const taken = ['a.png', 'a (2).png', '.profile']
  vi.stubGlobal('fetch', async (request: Request) => {
    const name = new URL(request.url).searchParams.get('filename')!
    return Response.json({ results: taken.includes(name) ? [{}] : [], _links: {} })
  })
  expect(await freeName('1', 'a.png')).toBe('a (3).png')
  expect(await freeName('1', 'b.png')).toBe('b.png')
  expect(await freeName('1', '.profile')).toBe('.profile (2)')
})
