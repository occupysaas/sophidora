import { api } from '../api/client'
import type { Search } from '../ui/search'

/** What someone types, as a label: in small letters, with hyphens where a label
 * can't have the character. The server has the same rules. */
export const asLabel = (text: string) => text.trim().toLowerCase().replace(/[\s\p{Cc},:]/gu, '-')
const fits = (name: string) => name !== '' && [...name].length <= 255

/** Finds labels that are in use, for SearchInput. With `added` it also offers what was typed. */
export const labels = (added?: (name: string) => string): Search => async (text, signal) => {
  const query = asLabel(text)
  if (query && !fits(query)) return { options: [] }
  const { data } = await api.GET('/api/sophidora/1/labels', { signal, params: { query: { query, limit: 21 } } })
  if (!data) throw new Error()
  const options = data.results.slice(0, 20).map((l) => ({ value: l.name, label: l.name }))
  const exact = options.some((o) => o.value === query)
  return { options: [...(added && query && !exact ? [{ value: query, label: added(query) }] : []), ...options], more: data.results.length > 20 }
}
