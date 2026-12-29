import { mount } from './mountForTest'
import { expect, it } from 'vitest'
import DocumentView, { isSafeLink } from './DocumentView'

const show = (...content: object[]) => mount(DocumentView, { document: { type: 'doc', content } })
const p = (...content: object[]) => ({ type: 'paragraph', content })

it('shows formatted text, with one link around all of its parts', () => {
  const link = { type: 'link', attrs: { href: 'https://example.com' } }
  const root = show({ type: 'heading', attrs: { level: 1 }, content: [{ type: 'text', text: 'Title' }] }, p({ type: 'text', text: 'a ', marks: [link] }, { type: 'text', text: 'b', marks: [link, { type: 'strong' }] }))
  expect(root.querySelector('h2')?.textContent).toBe('Title')
  expect(root.querySelectorAll('a')).toHaveLength(1)
  expect(root.querySelector('a')?.innerHTML).toBe('a <strong>b</strong>')
})

it('never turns a page into code', () => {
  const root = show(
    { type: 'storage', attrs: { name: 'script', source: '<script>alert(1)</script>' } },
    p({ type: 'text', text: '<img src=x>', marks: [{ type: 'format', attrs: { name: 'script' } }, { type: 'link', attrs: { href: 'javascript:alert(1)' } }] }),
    p({ type: 'inlineStorage', attrs: { name: 'x', source: '<iframe></iframe>' } }),
  )
  expect(root.querySelector('script, img, iframe, a')).toBeNull()
  expect(root.querySelector('pre')?.textContent).toBe('<script>alert(1)</script>')
  for (const href of ['javascript:x', ' javascript:x', '//evil.example', '/\\evil.example', 'data:text/html,x', undefined]) expect(isSafeLink(href)).toBe(false)
})

it('shows the words inside a macro that it does not know, and what a type it does not know holds', () => {
  const root = show({ type: 'macro', attrs: { name: 'acme', rich: true }, content: [p({ type: 'text', text: 'Words' })] }, { type: 'macro', attrs: { name: 'map', parameters: [{ name: 'at', value: 'Lisbon' }] } }, { type: 'later' })
  expect(root.textContent).toContain('Words')
  expect(root.textContent).toContain('at: Lisbon')
  expect(root.textContent).toContain('later')
})

it('gives lists and tables the direction of their text', () => {
  const item = (type: string) => ({ type, content: [p({ type: 'text', text: 'שלום' })] })
  const root = show({ type: 'orderedList', attrs: { storage: { start: '4' } }, content: [item('listItem')] }, { type: 'table', content: [{ type: 'tableRow', content: [item('tableCell')] }] })
  expect(root.querySelector('ol')?.outerHTML).toContain('<ol dir="rtl" start="4">')
  expect(root.querySelector('.page-table')?.getAttribute('dir')).toBe('rtl')
})
