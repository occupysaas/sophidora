<script setup lang="ts">
import { nextTick, ref, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { useTreeStore } from '../stores/tree'
import AppIcon from '../ui/AppIcon.vue'

// The pages below one page, or at the top of the space. Each branch loads when
// it is opened. With `pick` they are buttons to choose one, without `except`
// and what is below it.
const props = defineProps<{ space: string; parent?: string; pick?: boolean; except?: string; chosen?: string }>()
const emit = defineEmits<{ choose: [page: Schemas['TreeItem']] }>()
const { t } = useI18n()
const tree = useTreeStore()
const items = ref<Schemas['TreeItem'][]>([])
const cursor = ref<string>()
const state = ref<'loading' | 'failed' | 'done'>('loading')
const list = useTemplateRef<HTMLElement>('list')
// Opening one in the dialog doesn't open it in the sidebar.
const picked = ref(new Set<string>())
const isOpen = (id: string) => (props.pick ? picked.value : tree.opened).has(id)
const toggle = (id: string) => (props.pick ? void (picked.value.delete(id) || picked.value.add(id)) : tree.toggle(id))

let latest = 0
async function load(more = false) {
  const mine = ++latest
  if (!more && items.value.length === 0) state.value = 'loading'
  // After a change, as many as were shown before.
  const wanted = more ? 1 : Math.max(1, items.value.length)
  const found = more ? [...items.value] : []
  let next = more ? cursor.value : undefined
  const enough = found.length + wanted
  do {
    const { data } = await api.GET('/api/sophidora/1/spaces/{id}/tree', { params: { path: { id: props.space }, query: { parentId: props.parent, cursor: next } } }).catch(() => ({ data: undefined }))
    if (mine !== latest) return
    if (!data) {
      state.value = 'failed'
      return
    }
    found.push(...data.results)
    next = data._links.next ? new URL(data._links.next, 'http://site').searchParams.get('cursor') ?? undefined : undefined
  } while (next && found.length < enough)
  items.value = found
  cursor.value = next
  state.value = 'done'
}
async function showMore() {
  const before = items.value.length
  await load(true)
  await nextTick()
  list.value?.children[before]?.querySelector<HTMLElement>('a, [data-page]')?.focus()
}
watch(() => [props.space, props.parent], () => {
  items.value = []
  void load()
}, { immediate: true })
watch(() => tree.revision, () => load())
</script>

<template>
  <p v-if="state === 'loading'" class="px-3 py-2 text-sm text-muted">{{ t('state.loading') }}</p>
  <button v-else-if="state === 'failed'" type="button" class="min-h-11 cursor-pointer px-3 text-start text-sm text-accent hover:underline" @click="load()">{{ t('tree.failed') }}</button>
  <ul v-else ref="list" role="list">
    <template v-for="page in items" :key="page.id">
      <li v-if="page.id !== except">
        <div class="flex items-start">
          <button
            v-if="page.hasChildren"
            type="button"
            :aria-expanded="isOpen(page.id)"
            :aria-label="t('tree.below', { page: page.title })"
            class="flex h-11 w-8 shrink-0 cursor-pointer items-center justify-center rounded hover:bg-tag focus-visible:-outline-offset-3"
            @click="toggle(page.id)"
          ><AppIcon name="chevron" class="size-4!" :class="{ 'rotate-90 rtl:-rotate-90': isOpen(page.id) }" /></button>
          <span v-else class="w-8 shrink-0" />
          <button
            v-if="pick"
            type="button"
            data-page
            :aria-pressed="chosen === page.id"
            class="min-h-11 min-w-0 grow cursor-pointer rounded px-2 py-2 text-start wrap-anywhere hover:bg-tag focus-visible:-outline-offset-3 aria-pressed:bg-selected aria-pressed:font-bold aria-pressed:text-selected-ink"
            @click="emit('choose', page)"
          ><bdi>{{ page.title }}</bdi></button>
          <RouterLink
            v-else
            :to="`/pages/${page.id}`"
            :aria-current="tree.current === page.id ? 'page' : undefined"
            class="flex min-h-11 min-w-0 grow items-center rounded px-2 py-2 wrap-anywhere hover:bg-tag focus-visible:-outline-offset-3 aria-[current=page]:bg-selected aria-[current=page]:font-bold aria-[current=page]:text-selected-ink"
          ><bdi class="min-w-0">{{ page.title }}</bdi></RouterLink>
        </div>
        <TreeBranch v-if="page.hasChildren && isOpen(page.id)" class="ms-3" :space="space" :parent="page.id" :pick="pick" :except="except" :chosen="chosen" @choose="emit('choose', $event)" />
      </li>
    </template>
    <li v-if="cursor"><button type="button" class="ms-8 min-h-11 cursor-pointer px-2 text-start text-sm text-accent hover:underline focus-visible:-outline-offset-3" @click="showMore">{{ t('tree.more') }}</button></li>
  </ul>
</template>
