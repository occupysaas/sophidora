import { defineStore } from 'pinia'
import { ref } from 'vue'
import { api } from '../api/client'

/** How much the person hasn't read yet. */
export const useNewsStore = defineStore('news', () => {
  const unread = ref(0)
  let latest = 0
  async function count() {
    const mine = ++latest
    const { data } = await api.GET('/api/sophidora/1/notifications/count').catch(() => ({ data: undefined }))
    if (data && mine === latest) unread.value = data.unread
  }
  /** Marks those about a page as read, or all up to one. Says whether it worked. */
  async function read(which: { pageId: string } | { through: string }) {
    const { response } = await api.POST('/api/sophidora/1/notifications/read', { body: which }).catch(() => ({ response: undefined }))
    await count()
    return !!response?.ok
  }
  return { unread, count, read }
})
