<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import FormField from '../ui/FormField.vue'
import SearchInput from '../ui/SearchInput.vue'
import TreeBranch from './TreeBranch.vue'

// Chooses the page that `page` goes below, and then its place there.
const props = defineProps<{ page: Schemas['Page'] }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ saved: [] }>()
const { t } = useI18n()
const top = 'top'
const parent = ref<string>()
const siblings = ref<Schemas['TreeItem'][]>()
const after = ref('first')
const busy = ref(false)
const failed = ref(false)
watch(open, (shown) => {
  if (!shown) return
  parent.value = siblings.value = undefined
  failed.value = false
}, { immediate: true })

let latest = 0
async function choose(id: string) {
  const mine = ++latest
  parent.value = id
  siblings.value = undefined
  failed.value = false
  const { data } = await api.GET('/api/sophidora/1/spaces/{id}/tree', { params: { path: { id: props.page.spaceId }, query: { parentId: id === top ? undefined : id } } }).catch(() => ({ data: undefined }))
  if (mine !== latest) return
  failed.value = !data
  siblings.value = data?.results.filter((p) => p.id !== props.page.id) ?? []
  after.value = siblings.value.at(-1)?.id ?? 'first'
}
const places = computed(() => [{ value: 'first', label: t('page.first') }, ...(siblings.value ?? []).map((p) => ({ value: p.id, label: t('page.after', { page: p.title }) }))])

async function save() {
  if (busy.value || !parent.value || !siblings.value) return
  busy.value = true
  failed.value = false
  const { response } = await api.POST('/api/sophidora/1/pages/{id}/move', {
    params: { path: { id: props.page.id } },
    body: { parentId: parent.value === top ? null : parent.value, after: after.value === 'first' ? null : after.value },
  }).catch(() => ({ response: undefined }))
  busy.value = false
  if (response?.ok) {
    open.value = false
    emit('saved')
  } else failed.value = true
}
</script>

<template>
  <AppDialog v-model:open="open" :title="t('page.move')">
    <form id="move-form" novalidate @submit.prevent="save">
      <p id="move-label" class="mb-1 font-bold">{{ t('page.below') }}</p>
      <div role="group" aria-labelledby="move-label" class="mb-4 max-h-72 overflow-y-auto rounded border border-rule p-1">
        <button type="button" :aria-pressed="parent === top" class="min-h-11 w-full cursor-pointer rounded px-2 text-start hover:bg-tag focus-visible:-outline-offset-3 aria-pressed:bg-selected aria-pressed:font-bold aria-pressed:text-selected-ink" @click="choose(top)">{{ t('page.top') }}</button>
        <TreeBranch v-if="open" pick :space="page.spaceId" :except="page.id" :chosen="parent" @choose="choose($event.id)" />
      </div>
      <FormField v-if="siblings" :label="t('page.place')"><SearchInput v-model="after" :options="places" /></FormField>
      <div role="alert"><p v-if="failed" class="font-bold text-accent">{{ t('error.connection') }}</p></div>
    </form>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton type="submit" form="move-form" variant="primary" :disabled="!siblings" :aria-busy="busy">{{ t(busy ? 'state.loading' : 'page.moveAction') }}</AppButton>
    </template>
  </AppDialog>
</template>
