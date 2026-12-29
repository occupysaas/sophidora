import { api } from '../api/client'
import type { Search } from '../ui/search'

/** Finds people by name, for SearchInput. */
export const people: Search = async (query, signal) => {
  const { data } = await api.GET('/api/sophidora/1/people', { signal, params: { query: { query, limit: 21 } } })
  if (!data) throw new Error()
  return { options: data.results.slice(0, 20).map((p) => ({ value: p.id, label: p.name })), more: data.results.length > 20 }
}

/** The names of up to 250 people by their ids, also after they left. Those that
 * can't be found are missing. */
export async function namesOf(ids: string[]) {
  const { data } = ids.length ? await api.POST('/wiki/api/v2/users-bulk', { body: { accountIds: [...new Set(ids)] } }).catch(() => ({ data: undefined })) : { data: undefined }
  return new Map(data?.results.map((a) => [a.accountId, a.displayName]))
}
export const nameOf = async (id: string) => (await namesOf([id])).get(id)
