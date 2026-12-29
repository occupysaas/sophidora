import { api, type Schemas } from '../api/client'
import type { Mark, Node } from '../richtext/doc'
import type { Search } from '../ui/search'

export type PageName = Schemas['PageInSpace']
interface Resource { name?: string; attrs?: Record<string, string> }

export async function findPages(query: string, signal: AbortSignal, limit: number) {
  const { data } = await api.GET('/api/sophidora/1/pages', { signal, params: { query: { query, limit } } })
  if (!data) throw new Error()
  return data.results
}
/** Finds pages by title, for SearchInput. `keep` gets those that it shows. */
export const pages = (keep: (found: PageName[]) => void): Search => async (query, signal) => {
  const found = await findPages(query, signal, 21)
  keep(found)
  return { options: found.slice(0, 20).map((p) => ({ value: p.id, label: `${p.title} · ${p.spaceName}` })), more: found.length > 20 }
}

// The server finds out again where these lead, whenever it sends them.
const link = (resource: Resource, to: string, toName: string) => ({ type: 'resourceLink', attrs: { resource, to, toName } })
export const pageLink = (p: PageName) => link({ name: 'ri:page', attrs: { 'ri:space-key': p.spaceKey, 'ri:content-title': p.title } }, p.id, p.title)
export const mention = (id: string, name: string) => link({ name: 'ri:user', attrs: { 'ri:account-id': id } }, id, name)

export const resourceOf = (link: Node | Mark) => (link.attrs?.resource ?? {}) as Resource
/** Where a link leads on this site, if it does. */
export function ownAddress(link: Node | Mark): string | undefined {
  const { attrs = {} } = link
  if (link.type === 'link') return typeof attrs.href === 'string' && /^\/(pages|spaces)\//.test(attrs.href) ? attrs.href : undefined
  const { name, attrs: names } = resourceOf(link)
  if (name === 'ri:page' && typeof attrs.to === 'string' && /^\d+$/.test(attrs.to)) return `/pages/${attrs.to}`
  if (name === 'ri:space' && names?.['ri:space-key']) return `/spaces/${encodeURIComponent(names['ri:space-key'])}`
}
/** An address of this site without its name, so that it works wherever the site is. */
export const withoutSite = (href: string) => (href.startsWith(`${location.origin}/pages/`) ? href.slice(location.origin.length) : href)
