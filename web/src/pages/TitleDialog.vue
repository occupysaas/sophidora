<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { focusError } from '../app/focus'
import { choices, ours, textOf } from '../templates/templates'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import CheckBox from '../ui/CheckBox.vue'
import FormField from '../ui/FormField.vue'
import type { Choice } from '../ui/search'
import SearchInput from '../ui/SearchInput.vue'
import TextInput from '../ui/TextInput.vue'

// Asks for the title of a new page below `page`, of a copy of it, or of the page itself.
const props = defineProps<{ action: 'create' | 'copy' | 'rename'; page: Schemas['Page'] }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ saved: [page: Schemas['Page']] }>()
const { t } = useI18n()
const title = ref('')
const before = ref('')
const withChildren = ref(false)
const tried = ref(false)
const busy = ref(false)
const failed = ref(false)
const taken = ref<string>()
const template = ref('')
const templates = ref<Choice[]>([])
async function findTemplates() {
  templates.value = ours(t)
  const space = props.page.spaceId
  const found = await choices(space, t).catch(() => undefined)
  if (found && space === props.page.spaceId) templates.value = found
}
watch(open, (shown) => {
  if (!shown) return
  title.value = before.value = props.action === 'create' ? '' : props.action === 'copy' ? t('page.copyTitle', { title: props.page.title }).slice(0, 255) : props.page.title
  withChildren.value = tried.value = failed.value = false
  taken.value = undefined
  template.value = ''
  if (props.action === 'create') void findTemplates()
}, { immediate: true })
const error = computed(() => {
  if (!tried.value) return ''
  if (!title.value.trim()) return t('page.titleMissing')
  return title.value === taken.value ? t('page.titleTaken') : ''
})
const texts = {
  create: ['page.create', 'action.create'],
  copy: ['page.copy', 'page.copyAction'],
  rename: ['page.rename', 'action.save'],
} as const

async function send() {
  const params = { path: { id: props.page.id } }
  if (template.value) {
    const document = await textOf(template.value, t)
    if (!document) throw new Error()
    return api.POST('/api/sophidora/1/pages', { body: { spaceId: props.page.spaceId, parentId: props.page.id, title: title.value, document } })
  }
  if (props.action === 'create') return api.POST('/wiki/api/v2/pages', { body: { spaceId: props.page.spaceId, parentId: props.page.id, title: title.value } })
  if (props.action === 'copy') return api.POST('/api/sophidora/1/pages/{id}/copy', { params, body: { parentId: props.page.parentId, title: title.value, withChildren: withChildren.value } })
  return api.PUT('/wiki/api/v2/pages/{id}/title', { params, body: { status: 'current', title: title.value } })
}
async function save() {
  tried.value = true
  if (busy.value) return
  if (error.value) return focusError('#title-form')
  busy.value = true
  failed.value = false
  const reply = await send().catch(() => ({ data: undefined, error: undefined }))
  busy.value = false
  if (reply.data) {
    open.value = false
    emit('saved', reply.data)
  } else if (reply.error?.error.fields?.title) {
    taken.value = title.value
    await focusError('#title-form')
  } else failed.value = true
}
</script>

<template>
  <AppDialog v-model:open="open" :title="t(texts[action][0])" :dirty="title !== before || withChildren || !!template">
    <form id="title-form" novalidate @submit.prevent="save">
      <FormField :label="t('page.title')" :error="error"><TextInput v-model="title" maxlength="255" dir="auto" autocomplete="off" /></FormField>
      <FormField v-if="action === 'create'" :label="t('templates.template')" :hint="t('templates.empty')"><SearchInput v-model="template" :options="templates" clearable /></FormField>
      <CheckBox v-if="action === 'copy'" v-model="withChildren" :label="t('page.copyChildren')" />
      <div role="alert"><p v-if="failed" class="font-bold text-accent">{{ t('error.connection') }}</p></div>
    </form>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton type="submit" form="title-form" variant="primary" :aria-busy="busy">{{ t(busy ? 'state.loading' : texts[action][1]) }}</AppButton>
    </template>
  </AppDialog>
</template>
