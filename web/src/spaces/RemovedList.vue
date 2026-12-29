<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { namesOf } from '../app/people'
import { useTreeStore } from '../stores/tree'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import { useCursorList } from '../ui/cursorList'
import EmptyState from '../ui/EmptyState.vue'
import ListPager from '../ui/ListPager.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'

// The trash or the archive of a space. `changed` says that the other one may be
// different now.
type Removed = Schemas['RemovedPage']
const props = defineProps<{ space: string; status: Schemas['PageRemoval']['to'] }>()
const emit = defineEmits<{ changed: [] }>()
const { t, locale } = useI18n()
const tree = useTreeStore()
const canChange = ref(false)
const names = ref(new Map<string, string>())
const list = useCursorList<Removed>(async (cursor) => {
  const { data } = await api.GET('/api/sophidora/1/spaces/{id}/removed', { params: { path: { id: props.space }, query: { status: props.status, cursor } } })
  if (data) {
    canChange.value = data.canChange
    names.value = new Map([...names.value, ...await namesOf(data.results.flatMap((p) => p.removedBy ?? []))])
  }
  return data
})
void list.restart()
defineExpose({ restart: () => list.restart() })

const chosen = ref<Removed>()
const asking = ref(false)
const busy = ref(false)
const problem = ref('')
const said = ref('')
function ask(page: Removed) {
  chosen.value = page
  problem.value = ''
  asking.value = true
}
async function send(request: Promise<{ response: Response }>, words: Record<number, string>) {
  if (busy.value) return false
  busy.value = true
  said.value = ''
  const { response } = await request.catch(() => ({ response: undefined }))
  busy.value = false
  problem.value = response?.ok ? '' : t(words[response?.status ?? 0] ?? 'error.connection')
  if (!response?.ok) return false
  await list.restart()
  return true
}
async function bringBack(page: Removed) {
  const done = await send(api.POST('/api/sophidora/1/pages/{id}/bring-back', { params: { path: { id: page.id } } }), { 400: 'removed.hiddenAbove', 403: 'removed.refused' })
  if (!done) return
  said.value = t('removed.back', { page: page.title })
  tree.changed()
  emit('changed')
}
async function purge() {
  if (await send(api.DELETE('/api/sophidora/1/pages/{id}/removed', { params: { path: { id: chosen.value!.id } } }), { 403: 'removed.notOwner' })) asking.value = false
}
const date = (value: string) => new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(value))
</script>

<template>
  <div role="alert"><p v-if="problem && !asking" class="mt-4 font-bold text-accent">{{ problem }}</p></div>
  <p role="status"><span v-if="said" class="mt-4 inline-block rounded bg-tag px-3 py-1 font-bold wrap-anywhere">{{ said }}</span></p>
  <LoadingSpinner v-if="list.state === 'loading'" />
  <EmptyState v-else-if="list.state === 'failed'" class="mt-4" :title="t('error.title')" :text="t('error.text')"><AppButton @click="list.reload">{{ t('error.retry') }}</AppButton></EmptyState>
  <EmptyState v-else-if="!list.items.length" class="mt-4" :title="t(status === 'trashed' ? 'removed.noTrash' : 'removed.noArchive')" />
  <ul v-else role="list" class="divide-y divide-hair border-b border-hair">
    <li v-for="p in list.items" :key="p.id" class="flex flex-wrap items-center gap-x-6 gap-y-2 py-3">
      <div class="min-w-0 grow basis-60">
        <RouterLink :to="`/pages/${p.id}`" class="inline-block max-w-full py-1 font-bold wrap-anywhere hover:underline"><bdi>{{ p.title }}</bdi></RouterLink>
        <p class="text-sm wrap-anywhere text-muted"><template v-if="p.removedBy"><bdi>{{ names.get(p.removedBy) ?? '?' }}</bdi>, </template><bdi>{{ date(p.removedAt) }}</bdi><template v-if="p.below"> · {{ t('removed.below', { count: p.below }) }}</template></p>
      </div>
      <div v-if="canChange" class="flex flex-wrap gap-2">
        <AppButton :aria-busy="busy" @click="bringBack(p)">{{ t('space.restore') }}<span class="sr-only">: {{ p.title }}</span></AppButton>
        <AppButton v-if="status === 'trashed'" variant="danger" @click="ask(p)">{{ t('removed.purge') }}<span class="sr-only">: {{ p.title }}</span></AppButton>
      </div>
    </li>
  </ul>
  <ListPager :list="list" />
  <AppDialog v-model:open="asking" :title="t('removed.purgeQuestion')">
    <p class="mb-2 font-bold wrap-anywhere"><bdi>{{ chosen?.title }}</bdi></p>
    <p v-if="chosen?.below">{{ t('removed.below', { count: chosen.below }) }}</p>
    <p>{{ t('removed.purgeText') }} <strong>{{ t('imported.final') }}</strong></p>
    <div role="alert"><p v-if="problem" class="mt-2 font-bold text-accent">{{ problem }}</p></div>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton variant="danger" :aria-busy="busy" @click="purge">{{ t(busy ? 'state.loading' : 'removed.purge') }}</AppButton>
    </template>
  </AppDialog>
</template>
