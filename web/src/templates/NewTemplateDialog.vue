<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { focusError } from '../app/focus'
import { pages } from '../links/links'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import FormField from '../ui/FormField.vue'
import SearchInput from '../ui/SearchInput.vue'
import TextInput from '../ui/TextInput.vue'
import { withoutComments } from './templates'

// Adds a template to a space, or without one to the server.
const props = defineProps<{ space?: string }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ created: [template: Schemas['Template']] }>()
const { t } = useI18n()
const name = ref('')
const from = ref('')
const tried = ref(false)
const busy = ref(false)
const taken = ref<string>()
const problem = ref('')
const find = pages(() => {})
watch(open, (shown) => {
  if (!shown) return
  name.value = from.value = problem.value = ''
  tried.value = false
  taken.value = undefined
}, { immediate: true })
const error = computed(() => (!tried.value ? '' : !name.value.trim() ? t('templates.nameMissing') : name.value === taken.value ? t('templates.nameTaken') : ''))

async function send() {
  let document: Schemas['Document'] = { type: 'doc', content: [] }
  if (from.value) {
    const { data } = await api.GET('/api/sophidora/1/pages/{id}/document', { params: { path: { id: from.value } } })
    if (!data) throw new Error()
    document = withoutComments(data.document)
  }
  return api.POST('/api/sophidora/1/templates', { body: { spaceId: props.space, name: name.value, document } })
}
async function save() {
  tried.value = true
  if (busy.value) return
  if (error.value) return focusError('#new-template')
  busy.value = true
  problem.value = ''
  const { data, error: refused, response } = await send().catch(() => ({ data: undefined, error: undefined, response: undefined }))
  busy.value = false
  if (data) {
    open.value = false
    emit('created', data)
  } else if (refused?.error.fields?.name) {
    taken.value = name.value
    await focusError('#new-template')
  } else problem.value = t(response?.status === 403 ? 'templates.refused' : response?.status === 400 ? 'edit.notStored' : 'error.connection')
}
</script>

<template>
  <AppDialog v-model:open="open" :title="t('templates.create')" :dirty="!!(name || from)">
    <form id="new-template" novalidate @submit.prevent="save">
      <FormField :label="t('templates.nameLabel')" :error="error"><TextInput v-model="name" maxlength="200" dir="auto" autocomplete="off" /></FormField>
      <FormField :label="t('templates.from')" :hint="t('templates.fromHint')"><SearchInput v-model="from" :search="find" clearable /></FormField>
      <div role="alert"><p v-if="problem" class="font-bold text-accent">{{ problem }}</p></div>
    </form>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton type="submit" form="new-template" variant="primary" :aria-busy="busy">{{ t(busy ? 'state.loading' : 'action.create') }}</AppButton>
    </template>
  </AppDialog>
</template>
