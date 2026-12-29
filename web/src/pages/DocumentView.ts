import { defineComponent, h, type PropType, type VNodeChild } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Schemas } from '../api/client'

type Node = Schemas['DocumentNode']
type Mark = Schemas['DocumentMark']

/** Other addresses, such as javascript:, could run code. */
export const isSafeLink = (href: unknown): href is string => typeof href === 'string' && /^(?:https?:\/\/|mailto:|tel:|\/(?![/\\])|#)/i.test(href)

const lists: Record<string, string> = { bulletList: 'ul', orderedList: 'ol', listItem: 'li', blockquote: 'blockquote' }
const formats: Record<string, string> = { strong: 'strong', em: 'em', code: 'code', underline: 'u' }
// Names from a page never become elements unless they are here.
const others: Record<string, string> = { b: 'strong', strong: 'strong', i: 'em', em: 'em', u: 'u', s: 's', del: 'del', small: 'small', code: 'code', tt: 'code', sub: 'sub', sup: 'sup' }
const isLink = (mark: Mark) => mark.type === 'link' || mark.type === 'resourceLink'

/** Shows the text of a page. What we can't show is there as text, never as HTML. */
export default defineComponent({
  props: { document: { type: Object as PropType<Schemas['Document']>, required: true } },
  setup(props) {
    const { t } = useI18n()
    const text = (value: unknown) => (typeof value === 'string' ? value : '')

    function unknown(name: string, source: string, inline: boolean) {
      const label = t('page.unknown', { name })
      if (inline || !source) return h('span', { class: 'page-unknown', title: source || undefined }, label)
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

    function piece(node: Node): VNodeChild {
      switch (node.type) {
        case 'text': return node.text
        case 'hardBreak': return h('br')
        case 'emoji': return `:${text(node.attrs?.name)}:`
        case 'image': return h('span', { class: 'page-unknown' }, t('page.picture', { name: text(node.attrs?.alt) || target(node) }))
        case 'resourceLink': return h('span', { class: 'page-link' }, target(node) || t('page.link'))
        case 'inlineMacro': return unknown(text(node.attrs?.name), settings(node), true)
      }
      return unknown(text(node.attrs?.name) || node.type, text(node.attrs?.source), true)
    }
    function formatted(node: Node) {
      return (node.marks ?? []).filter((m) => !isLink(m)).reduceRight<VNodeChild>((inner, mark) => {
        const tag = mark.type === 'subsup' ? (mark.attrs?.type === 'sub' ? 'sub' : 'sup') : mark.type === 'format' ? others[text(mark.attrs?.name)] : formats[mark.type]
        return tag ? h(tag, [inner]) : inner
      }, piece(node))
    }
    function inline(nodes: Node[] = []) {
      const out: VNodeChild[] = []
      for (let i = 0; i < nodes.length; ) {
        const link = nodes[i]!.marks?.find(isLink)
        if (!link) {
          out.push(formatted(nodes[i++]!))
          continue
        }
        // One link around all of its text, however that is formatted.
        const same = JSON.stringify(link)
        const inside: VNodeChild[] = []
        while (i < nodes.length && JSON.stringify(nodes[i]!.marks?.find(isLink)) === same) inside.push(formatted(nodes[i++]!))
        const href = link.type === 'link' ? link.attrs?.href : undefined
        out.push(isSafeLink(href) ? h('a', { href, rel: 'noreferrer' }, inside) : h('span', { class: 'page-link' }, inside))
      }
      return out
    }

    function block(node: Node): VNodeChild {
      const { type, attrs = {}, content = [] } = node
      const inner = () => content.map(block)
      if (lists[type]) return h(lists[type], { dir: type === 'listItem' ? undefined : 'auto' }, inner())
      switch (type) {
        case 'paragraph': return h(attrs.bare ? 'div' : 'p', { dir: 'auto' }, inline(content))
        // The title of the page is level 1.
        case 'heading': return h(`h${Math.min(6, Math.max(1, Number(attrs.level) || 1) + 1)}`, { dir: 'auto' }, inline(content))
        case 'rule': return h('hr')
        case 'codeBlock': return h('pre', { dir: 'ltr', tabindex: 0 }, [h('code', content.map((n) => n.text))])
        case 'table': return h('div', { class: 'page-table', dir: 'auto', tabindex: 0, role: 'group', 'aria-label': t('page.table') }, [h('table', [h('tbody', inner())])])
        case 'tableRow': return h('tr', inner())
        case 'tableCell':
        case 'tableHeader': return h(type === 'tableCell' ? 'td' : 'th', { colspan: Number(attrs.colspan) || undefined, rowspan: Number(attrs.rowspan) || undefined }, inner())
        case 'layoutSection': return h('div', { class: 'page-columns' }, inner())
        case 'layout':
        case 'layoutColumn': return h('div', inner())
        case 'taskList': return h('ul', { dir: 'auto', class: 'page-tasks', role: 'list' }, inner())
        case 'taskItem': {
          const done = attrs.status === 'complete'
          return h('li', [h('span', { role: 'img', 'aria-label': t(done ? 'page.taskDone' : 'page.taskOpen') }, done ? '☑' : '☐'), h('div', inner())])
        }
        case 'macro':
          if (!attrs.rich) return unknown(text(attrs.name), settings(node), false)
          return h('div', { class: 'page-macro' }, [h('p', { class: 'page-macro-name', dir: 'ltr' }, text(attrs.name)), ...inner()])
      }
      return unknown(text(attrs.name) || type, text(attrs.source), false)
    }
    return () => h('div', { class: 'page-text' }, props.document.content.map(block))
  },
})
