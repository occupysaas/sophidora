import { api, type Schemas } from '../api/client'
import type { Search } from '../ui/search'

export type Right = Schemas['SpaceRight']
/** Every right with its message, in the order in which they are shown. */
export const rights: { right: Right; label: string }[] = [
  { right: 'view', label: 'right.view' },
  { right: 'create', label: 'right.create' },
  { right: 'edit', label: 'right.edit' },
  { right: 'delete', label: 'right.delete' },
  { right: 'comment', label: 'right.comment' },
  { right: 'administer', label: 'right.administer' },
]
/** The rights that come with the chosen ones, as the server counts them. */
export const effective = (chosen: readonly Right[]): Right[] =>
  rights.map((r) => r.right).filter((r) => chosen.includes(r) || chosen.includes('administer') || (r === 'view' && chosen.length > 0))

/** Finds groups by name, for SearchInput. */
export const groups: Search = async (query, signal) => {
  const { data } = await api.GET('/api/sophidora/1/groups', { signal, params: { query: { query, limit: 20 } } })
  if (!data) throw new Error()
  return { options: data.results.map((g) => ({ value: g.id, label: g.name })), more: !!data._links.next }
}
