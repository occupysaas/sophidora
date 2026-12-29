import { expect, it } from 'vitest'
import { mount } from '../../pages/mountForTest'
import DocumentView from '../../pages/DocumentView'
import type { Node } from '../doc'
import { excerptOf, named, placesOf } from './macros'

const p = (text: string): Node => ({ type: 'paragraph', content: [{ type: 'text', text }] })
const macro = (name: string, attrs: object = {}, ...content: Node[]): Node => ({ type: 'macro', attrs: { name, ...(content.length && { rich: true }), ...attrs }, ...(content.length && { content }) })
const setting = (name: string, value: string) => ({ parameters: [{ name, value }] })
const show = (whole: boolean, ...content: Node[]) => mount(DocumentView, { page: '7', whole, document: { type: 'doc', content } })

it('reads files and addresses in settings', () => {
  const file = (source: string) => named({ parameters: [{ name: 'name', source }] }, 'name', 'ri:attachment', 'ri:filename')
  expect(file('<ri:attachment ri:filename="a &amp; b.pdf"/>')).toBe('a & b.pdf')
  expect(file('<ri:attachment ri:filename="a.pdf"><ri:page ri:content-title="Other"/></ri:attachment>')).toBe('')
  expect(file('<img src="x" onerror="alert(1)">')).toBe('')
  expect(named(setting('name', 'b.pdf'), 'name', 'ri:attachment', 'ri:filename')).toBe('b.pdf')
})

it('shows documents and other sites as links, and never runs an address', () => {
  const root = show(true, macro('viewpdf', { parameters: [{ name: 'name', source: '<ri:attachment ri:filename="a b.pdf"/>' }] }),
    macro('widget', { parameters: [{ name: 'url', source: '<ri:url ri:value="https://example.com/v"/>' }] }), macro('widget', setting('url', 'javascript:alert(1)')))
  expect([...root.querySelectorAll('a')].map((a) => a.getAttribute('href'))).toEqual(['/api/sophidora/1/pages/7/file?name=a%20b.pdf', 'https://example.com/v'])
  expect(root.querySelector('details.page-unknown')?.textContent).toContain('javascript:alert(1)')
})

it('shows excerpts and properties as text, unless they are hidden', () => {
  const root = show(true, macro('excerpt', {}, p('Short')), macro('details', setting('hidden', 'true'), { type: 'heading', attrs: { level: 1 }, content: p('Secret').content }), macro('noformat', { body: '<b>x</b>' }), macro('expand', setting('', 'Why'), p('y')), macro('toc'))
  expect(root.textContent).toContain('Short')
  expect(root.textContent).not.toContain('Secret')
  expect(root.querySelector('pre')?.textContent).toBe('<b>x</b>')
  expect(root.querySelector('summary')?.textContent).toBe('Why')
})

it('finds the excerpt with a name, or the first', () => {
  const doc = { type: 'doc' as const, content: [macro('panel', {}, macro('excerpt', {}, p('one'))), macro('excerpt', setting('name', 'b'), p('two'))] }
  expect(excerptOf(doc, '')).toEqual([p('one')])
  expect(excerptOf(doc, 'b')).toEqual([p('two')])
  expect(excerptOf(doc, 'c')).toBeUndefined()
})

it('leads links to anchors, and prefers headings', () => {
  const anchor = (name: string): Node => ({ type: 'inlineMacro', attrs: { name: 'anchor', ...setting('', name) } })
  const heading: Node = { type: 'heading', attrs: { level: 1 }, content: [{ type: 'text', text: 'Parts' }] }
  const link: Node = { type: 'paragraph', content: [{ type: 'resourceLink', attrs: { anchor: 'Here' } }] }
  const content = [{ type: 'paragraph', content: [anchor('Here'), anchor('Parts'), anchor('Here')] }, heading, link]
  expect([...placesOf({ type: 'doc', content }).ids]).toEqual(['h-parts', 'h-here'])
  const root = show(true, ...content)
  expect(root.querySelectorAll('#h-here')).toHaveLength(1)
  expect(root.querySelector('a')?.getAttribute('href')).toBe('#h-here')
})

it('names an included page where it does not show it, and says when it is missing', () => {
  const root = show(false, macro('include', { ...setting('', 'Plan'), to: '9', toName: 'Plan' }), macro('include', setting('', 'Gone')))
  expect(root.querySelector('a')?.getAttribute('href')).toBe('/pages/9')
  expect(root.querySelectorAll('.page-unknown')).toHaveLength(2)
})
