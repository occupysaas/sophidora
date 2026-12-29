import { defineComponent, h, nextTick, onMounted, type PropType, type VNodeChild } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import type { Schemas } from '../api/client'
import { linesOf } from '../comments/selection'
import { fileUrl } from '../files/files'
import PagePicture from '../files/PagePicture'
import { ownAddress, resourceOf } from '../links/links'
import { addressOf, colourNames, colourOf, headingsOf, isPanel, levelsOf, outline, panelNames, setting, type Entry, type Heading } from '../richtext/blocks/blocks'
import { allText, formats, isSafeLink, startOf, textDirection, type Doc, type Mark, type Node } from '../richtext/doc'
import { readWidths, tableStyle } from '../richtext/tables/widths'
import ChildPages from './ChildPages.vue'

export { isSafeLink }

const lists: Record<string, string> = { bulletList: 'ul', orderedList: 'ol', listItem: 'li', blockquote: 'blockquote' }
const marks: Record<string, string> = { strong: 'strong', em: 'em', code: 'code', underline: 'u' }
const isLink = (mark: Mark) => mark.type === 'link' || mark.type === 'resourceLink'

/** Makes elements from parts of a page. What we can't show is there as text, never as HTML.
 * `page` is the one that its pictures and files are on. With `lines`, someone can
 * select text to comment on, and `comments` has the marks that show one. With
 * `headings`, blocks about the whole page show what they are about. */
export function drawing(t: ReturnType<typeof useI18n>['t'], page: string, { lines, comments, headings }: { lines?: Map<Node, number>; comments?: Map<unknown, string>; headings?: Map<Node, Heading> } = {}) {
  // Whatever isn't text counts as one character of its line.
  const whole = { 'data-piece': '' }
  const text = (value: unknown) => (typeof value === 'string' ? value : '')

  function unknown(name: string, source: string, inline: boolean) {
    const label = t('page.unknown', { name })
    if (inline || !source) return h('span', { ...whole, class: 'page-unknown', title: source || undefined }, label)
    return h('details', { class: 'page-unknown' }, [h('summary', label), h('pre', { dir: 'ltr', tabindex: 0 }, source)])
  }
  /** The parameters and plain text of a macro. */
  function settings(node: Node) {
    const parameters = Array.isArray(node.attrs?.parameters) ? (node.attrs.parameters as { name?: string; value?: string; source?: string }[]) : []
    return [...parameters.map((p) => `${p.name ?? ''}: ${p.value ?? p.source ?? ''}`), text(node.attrs?.body)].filter(Boolean).join('\n')
  }
  /** What a link or picture without a text of its own leads to. */
  function target(node: Node | Mark): string {
    const { attrs = {} } = (node.attrs?.resource ?? {}) as { attrs?: Record<string, string> }
    return attrs['ri:content-title'] ?? attrs['ri:filename'] ?? attrs['ri:value'] ?? attrs['ri:space-key'] ?? text(node.attrs?.anchor)
  }

  /** The name of a file on this page. Those on other pages aren't found yet. */
  function fileName(node: Node | Mark): string {
    const { name, attrs, in: elsewhere } = (node.attrs?.resource ?? {}) as { name?: string; attrs?: Record<string, string>; in?: unknown }
    return name === 'ri:attachment' && !elsewhere ? text(attrs?.['ri:filename']) : ''
  }
  function picture(node: Node) {
    const [name, alt] = [fileName(node), text(node.attrs?.alt)]
    const missing = t('page.picture', { name: alt || target(node) })
    if (!name) return h('span', { ...whole, class: 'page-unknown' }, missing)
    const width = Number((node.attrs?.storage as Record<string, string> | undefined)?.['ac:width'])
    return h(PagePicture, { ...whole, key: name, page, name, alt, missing, width: width > 0 ? width : undefined })
  }

  /** What to put on a link to another part of the wiki, or to a place on this page. */
  function leads(link: Node | Mark): Record<string, unknown> | undefined {
    const href = ownAddress(link)
    if (href) return { href, 'data-inside': '' }
    const place = !link.attrs?.resource && link.type === 'resourceLink' ? addressOf(text(link.attrs?.anchor)) : ''
    if (place && [...(headings?.values() ?? [])].some((one) => one.id === place)) return { href: `#${place}` }
  }
  /** Says why a link can't be used. */
  const nowhere = (link: Node | Mark) => (resourceOf(link).name === 'ri:page' ? t('links.missing') : undefined)

  function piece(node: Node): VNodeChild {
    switch (node.type) {
      case 'text': return node.text
      case 'hardBreak': return h('br')
      case 'emoji': return h('span', whole, `:${text(node.attrs?.name)}:`)
      case 'image': return picture(node)
      case 'resourceLink':
        if (resourceOf(node).name === 'ri:user') return h('span', { ...whole, class: 'page-mention' }, [h('bdi', `@${text(node.attrs?.toName) || t('links.nobody')}`)])
        return h('span', { ...whole, class: 'page-link', title: ownAddress(node) ? undefined : nowhere(node) }, target(node) || t('page.link'))
      case 'inlineMacro':
        if (node.attrs?.name === 'status') return h('span', { ...whole, class: ['page-status', `page-status-${colourOf(node.attrs).toLowerCase()}`] }, [h('bdi', setting(node.attrs, 'title') || t(colourNames[colourOf(node.attrs)]))])
        return unknown(text(node.attrs?.name), settings(node), true)
    }
    return unknown(text(node.attrs?.name) || node.type, text(node.attrs?.source), true)
  }
  function formatted(node: Node) {
    return (node.marks ?? []).filter((m) => !isLink(m)).reduceRight<VNodeChild>((inner, mark) => {
      const comment = mark.type === 'comment' && comments?.get(mark.attrs?.ref)
      if (comment) return h('mark', { class: 'page-comment', 'data-comment': comment }, [inner])
      const tag = mark.type === 'subsup' ? (mark.attrs?.type === 'sub' ? 'sub' : 'sup') : mark.type === 'format' ? formats[text(mark.attrs?.name)] : marks[mark.type]
      return tag ? h(tag, [inner]) : inner
    }, piece(node))
  }
  function inline(nodes: Node[] = []) {
    const out: VNodeChild[] = []
    for (let i = 0; i < nodes.length; ) {
      const link = nodes[i]!.marks?.find(isLink)
      if (!link) {
        const node = nodes[i++]!
        const name = node.type === 'image' || node.type === 'resourceLink' ? fileName(node) : ''
        const to = name ? { href: fileUrl(page, name) } : node.type === 'resourceLink' ? leads(node) : undefined
        out.push(to ? h('a', to, [formatted(node)]) : formatted(node))
        continue
      }
      // One link around all of its text, however that is formatted.
      const same = JSON.stringify(link)
      const inside: VNodeChild[] = []
      while (i < nodes.length && JSON.stringify(nodes[i]!.marks?.find(isLink)) === same) inside.push(formatted(nodes[i++]!))
      const file = fileName(link)
      const href = link.type === 'link' ? link.attrs?.href : file && fileUrl(page, file)
      const own = leads(link)
      out.push(own ? h('a', own, inside) : isSafeLink(href) ? h('a', { href, rel: 'noreferrer' }, inside) : h('span', { class: 'page-link', title: nowhere(link) }, inside))
    }
    return out
  }

  function tableOf(columns: unknown, rows: VNodeChild[]) {
    const widths = readWidths(columns)
    if (!widths.some(Boolean)) return h('table', [h('tbody', rows)])
    return h('table', { style: tableStyle(widths) }, [h('colgroup', widths.map((width) => h('col', { style: { width } }))), h('tbody', rows)])
  }

  const entries = (all: Entry[]): VNodeChild => h('ul', all.map(({ heading, below }) => h('li', [h('a', { href: `#${heading.id}`, dir: 'auto' }, heading.text), below.length ? entries(below) : undefined])))
  function macro(node: Node, inner: () => VNodeChild[]): VNodeChild {
    const { attrs = {} } = node
    const [name, title] = [text(attrs.name), setting(attrs, 'title')]
    if (!attrs.rich) {
      // Those about another page aren't built yet.
      const ours = name === 'toc' || (name === 'children' && !(attrs.parameters as { name?: string }[] | undefined)?.some((p) => p.name === 'page'))
      if (!ours) return unknown(name, settings(node), false)
      const label = t(name === 'toc' ? 'blocks.toc' : 'blocks.children')
      if (!headings) return h('p', { class: 'page-unknown' }, label)
      if (name === 'children') return h(ChildPages, { page })
      const all = outline(headings.values(), ...levelsOf(attrs))
      return all.length ? h('nav', { class: 'page-contents', 'aria-label': label }, [entries(all)]) : undefined
    }
    if (isPanel(name)) {
      const kind = t(panelNames[name])
      const heading = title || (name === 'panel' ? '' : kind)
      return h('div', { class: `page-panel page-panel-${name}`, role: 'note', 'aria-label': kind }, [heading ? h('p', { class: 'page-panel-title', dir: 'auto' }, heading) : undefined, ...inner()])
    }
    if (name === 'expand') return h('details', { class: 'page-expand' }, [h('summary', { dir: 'auto' }, title || t('blocks.more')), h('div', inner())])
    if (name === 'section') return h('div', { class: 'page-columns' }, inner())
    if (name === 'column') return h('div', inner())
    return h('div', { class: 'page-macro' }, [h('p', { class: 'page-macro-name', dir: 'ltr' }, name), ...inner()])
  }

  const direction = (node: Node) => textDirection(allText(node))
  function block(node: Node): VNodeChild {
    const { type, attrs = {}, content = [] } = node
    const inner = () => content.map(block)
    if (lists[type]) return h(lists[type], { dir: type === 'listItem' ? undefined : direction(node), start: type === 'orderedList' ? startOf(attrs) : undefined }, inner())
    switch (type) {
      case 'paragraph': return h(attrs.bare ? 'div' : 'p', { dir: 'auto', 'data-line': lines?.get(node) }, inline(content))
      // The title of the page is level 1.
      case 'heading': return h(`h${Math.min(6, Math.max(1, Number(attrs.level) || 1) + 1)}`, { dir: 'auto', id: headings?.get(node)?.id, 'data-level': attrs.level, 'data-line': lines?.get(node) }, inline(content))
      case 'rule': return h('hr')
      case 'codeBlock': return h('pre', { dir: 'ltr', tabindex: 0 }, [h('code', content.map((n) => n.text))])
      case 'table': return h('div', { class: 'page-table', dir: direction(node), tabindex: 0, role: 'group', 'aria-label': t('page.table') }, [tableOf(attrs.columns, inner())])
      case 'tableRow': return h('tr', inner())
      case 'tableCell':
      case 'tableHeader': return h(type === 'tableCell' ? 'td' : 'th', { colspan: Number(attrs.colspan) || undefined, rowspan: Number(attrs.rowspan) || undefined }, inner())
      case 'layoutSection': return h('div', { class: 'page-columns', 'data-columns': attrs.columns }, inner())
      case 'layout':
      case 'layoutColumn': return h('div', inner())
      case 'taskList': return h('ul', { dir: direction(node), class: 'page-tasks', role: 'list' }, inner())
      case 'taskItem': {
        const done = attrs.status === 'complete'
        return h('li', [h('span', { role: 'img', 'aria-label': t(done ? 'page.taskDone' : 'page.taskOpen') }, done ? '☑' : '☐'), h('div', inner())])
      }
      case 'macro':
        return macro(node, inner)
    }
    return unknown(text(attrs.name) || type, text(attrs.source), false)
  }
  return { block, piece }
}

/** Shows the text of a page. `comments` are those to show on it. With `whole` it is
 * the page itself, so there is only one, and its headings have addresses. */
export default defineComponent({
  props: { document: { type: Object as PropType<Doc>, required: true }, page: { type: String, required: true }, comments: Array as PropType<Schemas['CommentMarker'][]>, whole: Boolean },
  setup(props) {
    const { t } = useI18n()
    const router = useRouter()
    /** Opens our own pages without loading everything again. */
    function follow(event: MouseEvent) {
      const link = (event.target as Element).closest<HTMLAnchorElement>('a[data-inside]')
      if (!link || event.defaultPrevented || event.button || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return
      event.preventDefault()
      void router.push(link.getAttribute('href')!)
    }
    // The browser looks for the place in the address before the text is here.
    onMounted(async () => {
      if (!props.whole || !location.hash.startsWith('#h-')) return
      await nextTick()
      try {
        document.getElementById(decodeURIComponent(location.hash.slice(1)))?.scrollIntoView()
      } catch {
        // It isn't a proper address.
      }
    })
    return () => {
      const lines = props.comments && new Map(linesOf(props.document).map((line, i) => [line, i]))
      const { block } = drawing(t, props.page, { lines, comments: new Map(props.comments?.map((c) => [c.marker, c.id])), headings: props.whole ? headingsOf(props.document) : undefined })
      return h('div', { class: 'page-text', onClick: follow }, props.document.content.map(block))
    }
  },
})
