import { defineStore } from 'pinia'
import { ref } from 'vue'
import type { Schemas } from '../api/client'

/** What the sidebar's tree shows. The page that is open says where it is. */
export const useTreeStore = defineStore('tree', () => {
  const space = ref<Schemas['Space']>()
  /** The page that is open, or nothing on the page of a space. */
  const current = ref<string>()
  /** The pages whose children are shown. */
  const opened = ref(new Set<string>())
  /** Goes up when pages were added, moved, renamed or deleted. */
  const revision = ref(0)

  function show(at: Schemas['Space'], page?: string, above: string[] = []) {
    if (space.value?.id !== at.id) opened.value = new Set(at.homepageId ? [at.homepageId] : [])
    space.value = at
    current.value = page
    for (const id of above) opened.value.add(id)
  }
  function toggle(id: string) {
    if (!opened.value.delete(id)) opened.value.add(id)
  }
  const changed = () => void revision.value++
  return { space, current, opened, revision, show, toggle, changed }
})
