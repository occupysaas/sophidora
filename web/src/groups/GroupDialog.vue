<script setup lang="ts">
import { ref, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { people } from '../app/people'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import { useCursorList } from '../ui/cursorList'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import IconButton from '../ui/IconButton.vue'
import ListPager from '../ui/ListPager.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import SearchInput from '../ui/SearchInput.vue'
import NameDialog from './NameDialog.vue'

// Who is in a group. Choosing someone adds them.
const props = defineProps<{ group: Schemas['Group'] }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ renamed: [group: Schemas['Group']]; deleted: [] }>()
const { t } = useI18n()
const heading = useTemplateRef<HTMLElement>('heading')
const renaming = ref(false)
const deleting = ref(false)
const person = ref('')
const busy = ref(false)
const failed = ref(false)

const list = useCursorList<Schemas['Person']>(async (cursor) =>
  (await api.GET('/api/sophidora/1/groups/{id}/members', { params: { path: { id: props.group.id }, query: { cursor } } })).data, () => heading.value)
watch(open, (shown) => {
  if (!shown) return
  person.value = ''
  failed.value = false
  void list.restart()
}, { immediate: true })

async function change(request: () => Promise<{ response: Response }>) {
  if (busy.value) return false
  busy.value = true
  const { response } = await request().catch(() => ({ response: undefined }))
  busy.value = false
  failed.value = !response?.ok
  return !failed.value
}
const path = (id: string) => ({ params: { path: { id: props.group.id, person: id } } })
async function add(id: string) {
  if (!id) return
  if (await change(() => api.PUT('/api/sophidora/1/groups/{id}/members/{person}', path(id)))) await list.restart()
  person.value = ''
}
async function remove(id: string) {
  if (!(await change(() => api.DELETE('/api/sophidora/1/groups/{id}/members/{person}', path(id))))) return
  await list.reload()
  // The button that had the focus is gone.
  heading.value?.focus()
}
async function removeGroup() {
  if (!(await change(() => api.DELETE('/api/sophidora/1/groups/{id}', { params: { path: { id: props.group.id } } })))) return
  deleting.value = open.value = false
  emit('deleted')
}
</script>

<template>
  <AppDialog v-model:open="open" large :title="group.name">
    <template #title><bdi class="normal-case wrap-anywhere">{{ group.name }}</bdi></template>
    <div class="mb-4 flex flex-wrap gap-2">
      <AppButton @click="renaming = true">{{ t('group.rename') }}</AppButton>
      <AppButton @click="deleting = true">{{ t('group.delete') }}</AppButton>
    </div>
    <h3 ref="heading" tabindex="-1" class="mb-2 font-bold outline-none">{{ t('group.members') }}</h3>
    <FormField :label="t('group.add')" class="max-w-md"><SearchInput v-model="person" :search="people" people :disabled="busy" @choose="add($event.value)" /></FormField>
    <div role="alert"><p v-if="failed && !deleting" class="mb-4 font-bold text-accent">{{ t('error.connection') }}</p></div>
    <LoadingSpinner v-if="list.state === 'loading'" />
    <EmptyState v-else-if="list.state === 'failed'" :title="t('error.title')" :text="t('error.text')"><AppButton @click="list.reload">{{ t('error.retry') }}</AppButton></EmptyState>
    <EmptyState v-else-if="list.items.length === 0" :title="t('group.noMembers')" />
    <ul v-else role="list" class="divide-y divide-hair border-y border-hair">
      <li v-for="p in list.items" :key="p.id" class="flex items-center gap-4 py-1">
        <bdi class="min-w-0 grow wrap-anywhere">{{ p.name }}</bdi>
        <IconButton icon="close" :label="t('group.remove', { name: p.name })" @click="remove(p.id)" />
      </li>
    </ul>
    <ListPager :list="list" />
    <NameDialog v-model:open="renaming" :group="group" @saved="emit('renamed', $event)" />
    <AppDialog v-model:open="deleting" :title="t('group.deleteQuestion')">
      <p class="mb-2 font-bold wrap-anywhere"><bdi>{{ group.name }}</bdi></p>
      <p>{{ t('group.deleteText') }}</p>
      <div role="alert"><p v-if="failed" class="mt-2 font-bold text-accent">{{ t('error.connection') }}</p></div>
      <template #footer="{ close }">
        <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
        <AppButton variant="danger" :aria-busy="busy" @click="removeGroup">{{ t(busy ? 'state.loading' : 'group.delete') }}</AppButton>
      </template>
    </AppDialog>
  </AppDialog>
</template>
