import { mount } from './mountForTest'
import { expect, it } from 'vitest'
import { selectionIn } from '../comments/selection'
import { resetGidora, useGidoraStatus } from '../gidora/gidora'
import DocumentView, { isSafeLink } from './DocumentView'

const show = (...content: object[]) => mount(DocumentView, { page: '7', document: { type: 'doc', content } })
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

it('shows pictures and links to files of the page, and names the others', () => {
  const file = { name: 'ri:attachment', attrs: { 'ri:filename': 'a b.png' } }
  const root = show(
    p({ type: 'image', attrs: { resource: file, alt: 'A bicycle', storage: { 'ac:width': '300' } } }),
    p({ type: 'image', attrs: { resource: file }, marks: [{ type: 'link', attrs: { href: 'https://example.com/' } }] }),
    p({ type: 'text', text: 'the plan', marks: [{ type: 'resourceLink', attrs: { resource: file } }] }),
    p({ type: 'image', attrs: { resource: { ...file, in: { name: 'ri:page', attrs: { 'ri:content-title': 'Other' } } } } }),
    p({ type: 'image', attrs: { resource: { name: 'ri:url', attrs: { 'ri:value': 'https://example.com/x.png' } } } }),
  )
  const [first, second] = root.querySelectorAll('img')
  expect([first!.getAttribute('src'), first!.alt, first!.getAttribute('width')]).toEqual(['/api/sophidora/1/pages/7/file?name=a%20b.png&size=large', 'A bicycle', '300'])
  expect(second!.alt).toBe('a b.png')
  expect([...root.querySelectorAll('a')].map((a) => a.getAttribute('href'))).toEqual(['/api/sophidora/1/pages/7/file?name=a%20b.png', 'https://example.com/', '/api/sophidora/1/pages/7/file?name=a%20b.png'])
  expect([...root.querySelectorAll('.page-unknown')].map((e) => e.textContent)).toEqual(['Picture: a b.png', 'Picture: https://example.com/x.png'])
})

it('marks the text of open comments only, and numbers the lines that can have some', () => {
  const about = (ref: string) => ({ type: 'comment', attrs: { ref } })
  const document = { type: 'doc', content: [p({ type: 'text', text: 'a' }), { type: 'codeBlock' }, p({ type: 'text', text: 'b', marks: [about('x')] }, { type: 'text', text: 'c', marks: [about('y')] })] }
  const root = mount(DocumentView, { page: '7', document, comments: [{ id: '4', marker: 'x' }] })
  expect([...root.querySelectorAll('mark')].map((m) => [m.textContent, m.dataset.comment])).toEqual([['b', '4']])
  expect([...root.querySelectorAll<HTMLElement>('[data-line]')].map((line) => line.dataset.line)).toEqual(['0', '1'])
})

it('shows the blocks that it knows', () => {
  const macro = (name: string, title: string, ...content: object[]) => ({ type: 'macro', attrs: { name, ...(content.length && { rich: true }), parameters: [{ name: 'title', value: title }] }, content })
  const status = { type: 'inlineMacro', attrs: { name: 'status', parameters: [{ name: 'colour', value: 'Red' }, { name: 'title', value: 'Late' }] } }
  const document = { type: 'doc', content: [{ type: 'macro', attrs: { name: 'toc', parameters: [{ name: 'maxLevel', value: '1' }] } }, { type: 'heading', attrs: { level: 1 }, content: [{ type: 'text', text: 'One' }] }, { type: 'heading', attrs: { level: 2 }, content: [{ type: 'text', text: 'Two' }] }, macro('warning', '', p({ type: 'text', text: 'Hot' })), macro('expand', 'Why', p(status))] }
  const root = mount(DocumentView, { page: '7', document, whole: true })
  expect([...root.querySelectorAll('nav a')].map((a) => a.getAttribute('href'))).toEqual(['#h-one'])
  expect(root.querySelector('h2')?.id).toBe('h-one')
  expect(root.querySelector('.page-panel-warning')?.textContent).toBe('WarningHot')
  expect(root.querySelector('details > summary')?.textContent).toBe('Why')
  expect(root.querySelector('.page-status-red')?.textContent).toBe('Late')
  // Only the page itself has addresses, or a comment or old version could have the same.
  const other = show(...document.content)
  expect(other.querySelector('[id], nav')).toBeNull()
})

it('counts an issue link as long as its text, so that comments behind it are on the right words', async () => {
  const href = 'https://gidora.example.com/browse/DEMO-1'
  const line = p({ type: 'text', text: 'See ' }, { type: 'text', text: href, marks: [{ type: 'link', attrs: { href } }] }, { type: 'text', text: ' before lunch' })
  useGidoraStatus(false).value = { enabled: true, url: 'https://gidora.example.com', connected: false }
  const document_ = { type: 'doc' as const, content: [line] }
  const root = mount(DocumentView, { page: '7', document: document_, comments: [] })
  document.body.append(root)
  try {
    expect(root.querySelector('.page-gidora-pill')).not.toBeNull()
    const last = root.querySelector('[data-line]')!.lastChild!
    const range = document.createRange()
    range.setStart(last, ' before '.length)
    range.setEnd(last, ' before lunch'.length)
    getSelection()!.removeAllRanges()
    getSelection()!.addRange(range)
    expect(selectionIn(root, document_ as never)?.text).toBe('lunch')
  } finally {
    root.remove()
    resetGidora()
  }
})
