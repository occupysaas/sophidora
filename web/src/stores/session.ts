import { defineStore } from 'pinia'
import { ref } from 'vue'
import { api, onRefused, type Schemas, type User } from '../api/client'
import { resetGidora } from '../gidora/gidora'

/** Who is signed in. The router loads it before the first page. It only decides
 * what to show: the server checks every request itself. */
export const useSessionStore = defineStore('session', () => {
  const status = ref<'unknown' | 'signedOut' | 'signedIn' | 'failed'>('unknown')
  const user = ref<User>()
  /** The largest file in bytes that people can add to a page. 0 if they can't. */
  const fileLimit = ref(0)

  function set(who: User | null) {
    if (user.value?.id !== who?.id) resetGidora()
    status.value = who ? 'signedIn' : 'signedOut'
    user.value = who ?? undefined
  }
  // The session can end while a page is open. Any refused request shows that.
  onRefused(() => set(null))

  function take(data: Schemas['Session']) {
    set(data.user)
    fileLimit.value = data.fileLimit
  }
  async function load() {
    const { data } = await api.GET('/api/sophidora/1/session').catch(() => ({ data: undefined }))
    if (data) take(data)
    else status.value = 'failed'
  }

  async function signIn(email: string, password: string): Promise<'done' | 'wrong' | 'limited' | 'failed'> {
    try {
      const { data, response } = await api.POST('/api/sophidora/1/session', { body: { email, password } })
      if (data) take(data)
      return data ? 'done' : response.status === 401 ? 'wrong' : response.status === 429 ? 'limited' : 'failed'
    } catch {
      return 'failed'
    }
  }

  /** Says whether it worked, so nobody walks away from an open session. With `url`,
   * the browser should go there to sign out at the provider too. */
  async function signOut(): Promise<{ done: boolean; url?: string }> {
    const { data } = await api.DELETE('/api/sophidora/1/session').catch(() => ({ data: undefined }))
    if (data) set(null)
    return { done: !!data, url: data?.url }
  }

  return { status, user, fileLimit, load, signIn, signOut }
})
