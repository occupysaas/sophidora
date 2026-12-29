// Macros from Confluence that a page shows, but that nobody adds here.
import type { Doc, Node } from '../doc'
import { addressOf, headingsOf, setting } from './blocks'

/** Those that show one file. */
const documents = ['viewpdf', 'viewdoc', 'viewxls', 'viewppt', 'view-file', 'multimedia']
export const showsFile = (name: string) => documents.includes(name)

type Attrs = Record<string, unknown>
const source = (attrs: Attrs, name: string) => (Array.isArray(attrs.parameters) ? (attrs.parameters as { name?: string; source?: string }[]) : []).find((p) => (p.name ?? '') === name)?.source ?? ''
/** Whether a macro has a setting, also one that isn't a text. */
export const has = (attrs: Attrs, name: string) => !!(setting(attrs, name) || source(attrs, name))
/** What a setting names, such as a file or an address. It is a text, or an element
 * with an attribute that has it. Nothing if it is about another page. */
export function named(attrs: Attrs, name: string, element: string, attribute: string): string {
  const inside = source(attrs, name)
  if (!inside) return setting(attrs, name)
  // Reading it this way runs nothing and loads nothing.
  const all = [...new DOMParser().parseFromString(inside, 'text/html').body.querySelectorAll('*')].filter((e) => e.tagName.startsWith('RI:'))
  return all.length === 1 && all[0]!.tagName.toLowerCase() === element ? all[0]!.getAttribute(attribute) ?? '' : ''
}

/** Excerpts and page properties can be there only for other pages. */
export const isHidden = (node: Node) => node.type === 'macro' && (node.attrs?.name === 'excerpt' || node.attrs?.name === 'details') && setting(node.attrs, 'hidden').toLowerCase() === 'true'

const find = (nodes: Node[] | undefined, fits: (node: Node) => boolean): Node | undefined => {
  for (const node of nodes ?? []) {
    const found = fits(node) ? node : find(node.content, fits)
    if (found) return found
  }
}
/** The part of a page that others can show: the one with this name, or the first. */
export const excerptOf = (doc: Doc, name: string) => find(doc.content, (n) => n.type === 'macro' && n.attrs?.name === 'excerpt' && !!n.attrs.rich && (!name || setting(n.attrs, 'name') === name))?.content

/** The places on a page that links can lead to, by their addresses: headings, and
 * anchors with a name that no heading has. */
export function placesOf(doc: Doc) {
  const headings = headingsOf(doc)
  const used = new Set([...headings.values()].map((h) => h.id))
  const anchors = new Map<Node, string>()
  const look = (node: Node) => {
    const id = node.attrs?.name === 'anchor' && node.type.endsWith('acro') ? addressOf(setting(node.attrs, '')) : 'h-'
    if (id !== 'h-' && !used.has(id)) {
      used.add(id)
      anchors.set(node, id)
    }
    node.content?.forEach(look)
  }
  doc.content.forEach(look)
  return { headings, anchors, ids: used }
}
