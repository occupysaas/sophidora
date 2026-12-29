import { api } from '../api/client'
import type { Search } from '../ui/search'

/** Finds people by name, for SearchInput. */
export const people: Search = async (query, signal) => {
  const { data } = await api.GET('/api/sophidora/1/people', { signal, params: { query: { query, limit: 21 } } })
  if (!data) throw new Error()
  return { options: data.results.slice(0, 20).map((p) => ({ value: p.id, label: p.name })), more: data.results.length > 20 }
}

/** Someone's name, also after they left. Nothing if it can't be found. */
export async function nameOf(id: string) {
  const { data } = await api.POST('/wiki/api/v2/users-bulk', { body: { accountIds: [id] } }).catch(() => ({ data: undefined }))
  return data?.results[0]?.displayName
}
