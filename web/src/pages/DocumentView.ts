import { defineComponent, h, nextTick, onMounted, type PropType, type VNodeChild } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import type { Schemas } from '../api/client'
import { lengthOf, linesOf } from '../comments/selection'
import { fileUrl } from '../files/files'
import PageFiles from '../files/PageFiles.vue'
import PagePicture from '../files/PagePicture'
import { isIssueKey, issueKeyFromUrl, loadGidoraStatus, useGidoraStatus } from '../gidora/gidora'
import { ownAddress, resourceOf } from '../links/links'
import { addressOf, colourNames, colourOf, isPanel, levelsOf, outline, panelNames, setting, type Entry } from '../richtext/blocks/blocks'
import GidoraIssuePill from '../richtext/blocks/GidoraIssuePill.vue'
import GidoraIssuesBlock from '../richtext/blocks/GidoraIssuesBlock.vue'
import { has, isHidden, named, placesOf, showsFile } from '../richtext/blocks/macros'
import { allText, formats, isSafeLink, startOf, textDirection, type Doc, type Mark, type Node } from '../richtext/doc'
import { readWidths, tableStyle } from '../richtext/tables/widths'
import ChildPages from './ChildPages.vue'
import IncludedPage from './IncludedPage.vue'

export { isSafeLink }

const lists: Record<string, string> = { bulletList: 'ul', orderedList: 'ol', listItem: 'li', blockquote: 'blockquote' }
const marks: Record<string, string> = { strong: 'strong', em: 'em', code: 'code', underline: 'u' }
const isLink = (mark: Mark) => mark.type === 'link' || mark.type === 'resourceLink'

/** Makes elements from parts of a page. What we can't show is there as text, never as HTML.
 * `page` is the one that its pictures and files are on. With `lines`, someone can
 * select text to comment on, and `comments` has the marks that show one. With
 * `places`, blocks about the whole page show what they are about. `editing` also
 * names what readers don't see. */
export function drawing(t: ReturnType<typeof useI18n>['t'], page: string, { lines, comments, places, editing, gidoraUrl }: { lines?: Map<Node, number>; comments?: Map<unknown, string>; places?: ReturnType<typeof placesOf>; editing?: boolean; gidoraUrl?: string } = {}) {
  // Whatever isn't text counts as one character of its line. What stands for some
  // text says how long that is.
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
    if (place && places?.ids.has(place)) return { href: `#${place}` }
  }
  /** Says why a link can't be used. */
  const nowhere = (link: Node | Mark) => (resourceOf(link).name === 'ri:page' ? t('links.missing') : undefined)

  /** A place that links lead to. There is nothing to see. */
  const anchor = (node: Node) => (editing ? h('span', { ...whole, class: 'page-unknown' }, t('blocks.place', { name: setting(node.attrs, '') })) : h('span', { ...whole, id: places?.anchors.get(node) }))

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
        if (node.attrs?.name === 'anchor') return anchor(node)
        if (node.attrs?.name === 'jira') {
          const key = setting(node.attrs, 'key').trim()
          if (isIssueKey(key)) {
            if (editing) return h('span', { ...whole, class: 'page-unknown', dir: 'ltr' }, key)
            return h('span', whole, [h(GidoraIssuePill, { issueKey: key, macroFallback: { name: 'jira', details: settings(node) } })])
          }
        }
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
      const grouped: Node[] = []
      const inside: VNodeChild[] = []
      while (i < nodes.length && JSON.stringify(nodes[i]!.marks?.find(isLink)) === same) {
        const part = nodes[i++]!
        grouped.push(part)
        inside.push(formatted(part))
      }
      const file = fileName(link)
      const href = link.type === 'link' ? link.attrs?.href : file && fileUrl(page, file)
      const own = leads(link)
      const gidoraKey = !own && !editing && link.type === 'link' && typeof href === 'string' && isSafeLink(href) && gidoraUrl ? issueKeyFromUrl(href, gidoraUrl) : ''
      if (gidoraKey) {
        const pill = h(GidoraIssuePill, { issueKey: gidoraKey, href: href as string, fallbackLabel: grouped.map(allText).join('') })
        const comment = grouped.flatMap((n) => n.marks ?? []).map((m) => m.type === 'comment' && comments?.get(m.attrs?.ref)).find(Boolean)
        out.push(h('span', { 'data-piece': lengthOf(grouped) }, [comment ? h('mark', { class: 'page-comment', 'data-comment': comment }, [pill]) : pill]))
      } else {
        out.push(own ? h('a', own, inside) : isSafeLink(href) ? h('a', { href, rel: 'noreferrer' }, inside) : h('span', { class: 'page-link', title: nowhere(link) }, inside))
      }
    }
    return out
  }

  function tableOf(columns: unknown, rows: VNodeChild[]) {
    const widths = readWidths(columns)
    if (!widths.some(Boolean)) return h('table', [h('tbody', rows)])
    return h('table', { style: tableStyle(widths) }, [h('colgroup', widths.map((width) => h('col', { style: { width } }))), h('tbody', rows)])
  }

  const entries = (all: Entry[]): VNodeChild => h('ul', all.map(({ heading, below }) => h('li', [h('a', { href: `#${heading.id}`, dir: 'auto' }, heading.text), below.length ? entries(below) : undefined])))
  /** The page that a macro names, if the reader can see it. */
  const leadsTo = (attrs: Record<string, unknown>) => (/^\d+$/.test(text(attrs.to)) ? text(attrs.to) : '')
  function included(attrs: Record<string, unknown>, excerpt: boolean, about: string): VNodeChild {
    const [to, title] = [leadsTo(attrs), text(attrs.toName)]
    if (!to) return h('p', { class: 'page-unknown', title: about }, t('links.missing'))
    if (places) return h(IncludedPage, { key: to, page: to, title, excerpt: excerpt ? setting(attrs, 'name') : undefined })
    const label = t('blocks.include', { page: title })
    return h('p', { class: 'page-unknown' }, editing ? label : [h('a', { href: `/pages/${to}`, 'data-inside': '' }, label)])
  }
  /** Files and addresses that a macro would show. They are links. */
  function linked(name: string, attrs: Record<string, unknown>): VNodeChild {
    const file = showsFile(name)
    if (file && has(attrs, 'page')) return
    const what = file ? named(attrs, 'name', 'ri:attachment', 'ri:filename') : named(attrs, 'url', 'ri:url', 'ri:value')
    const href = file ? fileUrl(page, what) : what
    if (!what || !isSafeLink(href)) return
    return h('p', editing ? { class: 'page-unknown' } : {}, editing ? what : [h('a', { href, rel: 'noreferrer', dir: 'auto' }, what)])
  }
  function macro(node: Node, inner: () => VNodeChild[]): VNodeChild {
    const { attrs = {} } = node
    const [name, title] = [text(attrs.name), setting(attrs, 'title')]
    if (!attrs.rich) {
      if (name === 'anchor') return anchor(node)
      if (name === 'noformat') return h('pre', { dir: 'ltr', tabindex: 0 }, text(attrs.body))
      if (name === 'jira') {
        const jql = (setting(attrs, 'jqlQuery') || setting(attrs, 'jql')).trim()
        const key = setting(attrs, 'key').trim()
        if (editing) {
          return h('p', { class: 'page-unknown' }, jql ? `${t('gidora.issuesBlock')}: ${jql}` : key ? `${t('gidora.title')}: ${key}` : t('gidora.issuesBlock'))
        }
        if (jql) {
          const limit = Number(setting(attrs, 'maximumIssues')) || 20
          return h(GidoraIssuesBlock, { jql, limit, columns: setting(attrs, 'columns'), macroDetails: settings(node) })
        }
        if (isIssueKey(key)) {
          return h(GidoraIssuePill, { issueKey: key, macroFallback: { name: 'jira', details: settings(node) } })
        }
        return unknown(name, settings(node), false)
      }
      if (name === 'include' || name === 'excerpt-include') return included(attrs, name !== 'include', settings(node))
      if (showsFile(name) || name === 'widget') return linked(name, attrs) ?? unknown(name, settings(node), false)
      const elsewhere = has(attrs, 'page')
      if ((name === 'attachments' || name === 'gallery') && !elsewhere) {
        return places ? h(PageFiles, { page, gallery: name === 'gallery' }) : h('p', { class: 'page-unknown' }, t(name === 'gallery' ? 'blocks.gallery' : 'files.title'))
      }
      // Child pages can be those of another page.
      const parent = elsewhere ? leadsTo(attrs) : page
      if (name !== 'toc' && (name !== 'children' || !parent)) return unknown(name, settings(node), false)
      const label = t(name === 'toc' ? 'blocks.toc' : 'blocks.children')
      if (!places) return h('p', { class: 'page-unknown' }, label)
      if (name === 'children') return h(ChildPages, { key: parent, page: parent })
      const all = outline(places.headings.values(), ...levelsOf(attrs))
      return all.length ? h('nav', { class: 'page-contents', 'aria-label': label }, [entries(all)]) : undefined
    }
    if (isHidden(node)) return
    if (name === 'excerpt' || name === 'details') return h('div', inner())
    if (isPanel(name)) {
      const kind = t(panelNames[name])
      const heading = title || (name === 'panel' ? '' : kind)
      return h('div', { class: `page-panel page-panel-${name}`, role: 'note', 'aria-label': kind }, [heading ? h('p', { class: 'page-panel-title', dir: 'auto' }, heading) : undefined, ...inner()])
    }
    if (name === 'expand') return h('details', { class: 'page-expand' }, [h('summary', { dir: 'auto' }, title || setting(attrs, '') || t('blocks.more')), h('div', inner())])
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
      case 'heading': return h(`h${Math.min(6, Math.max(1, Number(attrs.level) || 1) + 1)}`, { dir: 'auto', id: places?.headings.get(node)?.id, 'data-level': attrs.level, 'data-line': lines?.get(node) }, inline(content))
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

function hasGidoraCandidate(nodes: Node[] | undefined): boolean {
  for (const node of nodes ?? []) {
    if ((node.type === 'macro' || node.type === 'inlineMacro') && node.attrs?.name === 'jira') return true
    if (node.marks?.some((m) => m.type === 'link' && typeof m.attrs?.href === 'string' && /^https?:\/\/[^/]+\/(?:.*\/)?(?:browse|issues)\/[A-Z][A-Z0-9_]*-[1-9][0-9]*(?:[/?#]|$)/.test(m.attrs.href))) return true
    if (hasGidoraCandidate(node.content)) return true
  }
  return false
}

/** Shows the text of a page. `comments` are those to show on it. With `whole` it is
 * the page itself, so there is only one, and its headings have addresses. */
export default defineComponent({
  props: { document: { type: Object as PropType<Doc>, required: true }, page: { type: String, required: true }, comments: Array as PropType<Schemas['CommentMarker'][]>, whole: Boolean },
  setup(props) {
    const { t } = useI18n()
    const router = useRouter()
    const gidora = useGidoraStatus(false)
    if (hasGidoraCandidate(props.document.content)) void loadGidoraStatus()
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
      const { block } = drawing(t, props.page, {
        lines,
        comments: new Map(props.comments?.map((c) => [c.marker, c.id])),
        places: props.whole ? placesOf(props.document) : undefined,
        gidoraUrl: gidora.value?.enabled ? gidora.value.url : undefined,
      })
      return h('div', { class: 'page-text', onClick: follow }, props.document.content.map(block))
    }
  },
})
