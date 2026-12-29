<script setup lang="ts">
import { computed, ref, shallowRef, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { focusError } from '../app/focus'
import RichTextEditor from '../richtext/RichTextEditor.vue'
import { toEditor } from '../richtext/schema'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import TextInput from '../ui/TextInput.vue'

// Changes a template, or deletes it.
const props = defineProps<{ id: string }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ changed: [] }>()
const { t } = useI18n()
const editor = useTemplateRef('editor')
const start = shallowRef<Schemas['Template']>()
const state = ref<'loading' | 'failed' | 'refused' | 'done'>('loading')
const name = ref('')
const changed = ref(false)
const tried = ref(false)
const busy = ref(false)
const taken = ref<string>()
const problem = ref('')
const deleting = ref(false)
let latest = 0
async function load() {
  const mine = ++latest
  state.value = 'loading'
  problem.value = ''
  changed.value = tried.value = false
  taken.value = undefined
  const { data } = await api.GET('/api/sophidora/1/templates/{id}', { params: { path: { id: props.id } } }).catch(() => ({ data: undefined }))
  if (mine !== latest) return
  start.value = data
  name.value = data?.name ?? ''
  state.value = !data ? 'failed' : toEditor(data.document) ? 'done' : 'refused'
}
watch(open, (shown) => (shown ? void load() : latest++), { immediate: true })
const error = computed(() => (!tried.value ? '' : !name.value.trim() ? t('templates.nameMissing') : name.value === taken.value ? t('templates.nameTaken') : ''))
function done() {
  changed.value = false
  open.value = deleting.value = false
  emit('changed')
}
async function save() {
  tried.value = true
  if (busy.value || !editor.value) return
  if (error.value) return focusError('#template-form')
  busy.value = true
  problem.value = ''
  const body = { basedOn: start.value!.version, name: name.value, document: editor.value.read() }
  const reply = await api.PUT('/api/sophidora/1/templates/{id}', { params: { path: { id: props.id } }, body }).catch(() => ({ data: undefined, error: undefined, response: undefined }))
  busy.value = false
  if (reply.data) done()
  else if (reply.error?.error.fields?.name) {
    taken.value = name.value
    await focusError('#template-form')
  } else problem.value = t(({ 400: 'edit.notStored', 403: 'templates.refused', 404: 'templates.gone', 409: 'templates.old' } as Record<number, string>)[reply.response?.status ?? 0] ?? 'error.connection')
}
async function remove() {
  if (busy.value) return
  busy.value = true
  problem.value = ''
  const { response } = await api.DELETE('/api/sophidora/1/templates/{id}', { params: { path: { id: props.id } } }).catch(() => ({ response: undefined }))
  busy.value = false
  if (response?.ok || response?.status === 404) done()
  else problem.value = t(response?.status === 403 ? 'templates.refused' : 'error.connection')
}
</script>

<template>
  <AppDialog v-model:open="open" large :title="t('templates.edit')" :dirty="changed">
    <LoadingSpinner v-if="state === 'loading'" />
    <EmptyState v-else-if="state === 'failed'" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
    <EmptyState v-else-if="state === 'refused'" :title="t('edit.refused')" />
    <form v-else id="template-form" novalidate @submit.prevent="save">
      <FormField :label="t('templates.nameLabel')" :error="error"><TextInput v-model="name" maxlength="200" dir="auto" autocomplete="off" :readonly="busy" @input="changed = true" /></FormField>
      <FormField :label="t('edit.text')" :hint="t('templates.noFiles')"><RichTextEditor ref="editor" page="" :document="start!.document" :busy="busy" no-files @change="changed = true" /></FormField>
    </form>
    <AppDialog v-model:open="deleting" :title="t('templates.deleteQuestion')">
      <p class="mb-2 font-bold wrap-anywhere"><bdi>{{ start?.name }}</bdi></p>
      <p>{{ t('templates.deleteText') }} <strong>{{ t('imported.final') }}</strong></p>
      <div role="alert"><p v-if="problem" class="mt-2 font-bold text-accent">{{ problem }}</p></div>
      <template #footer="{ close }">
        <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
        <AppButton variant="danger" :aria-busy="busy" @click="remove">{{ t(busy ? 'state.loading' : 'templates.delete') }}</AppButton>
      </template>
    </AppDialog>
    <template v-if="state === 'done' || state === 'refused'" #footer="{ close }">
      <div role="alert" class="min-w-0 grow"><p v-if="problem && !deleting" class="font-bold text-accent">{{ problem }}</p></div>
      <AppButton @click="problem = ''; deleting = true">{{ t('templates.delete') }}</AppButton>
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton v-if="state === 'done'" type="submit" form="template-form" variant="primary" :aria-busy="busy">{{ t(busy ? 'state.loading' : 'action.save') }}</AppButton>
    </template>
  </AppDialog>
</template>
