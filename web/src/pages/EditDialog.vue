<script setup lang="ts">
import { computed, nextTick, ref, shallowRef, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { focusError } from '../app/focus'
import { nameOf } from '../app/people'
import { useUnsaved } from '../app/unsaved'
import ChangeList from '../history/ChangeList.vue'
import RichTextEditor from '../richtext/RichTextEditor.vue'
import { toEditor } from '../richtext/schema'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import TextInput from '../ui/TextInput.vue'

// Edits a page. What is written goes to the person's draft on the server every
// two seconds, so closing loses nothing. Publishing makes it a version.
const props = defineProps<{ id: string }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ published: []; closed: [] }>()
const { t, locale } = useI18n()
const editor = useTemplateRef('editor')
const state = ref<'loading' | 'failed' | 'refused' | 'done'>('loading')
const title = ref('')
const note = ref('')
const start = shallowRef<Schemas['Document']>()
/** The version that the text was made from. */
const basedOn = ref(0)
/** When the draft that was opened is from, if there was one. */
const continued = ref<string>()
const behind = ref(false)
const busy = ref(false)
const tried = ref(false)
const taken = ref<string>()
const problem = ref('')
/** Files are on their way to the page. */
const uploading = ref(false)
const date = (value: string) => new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(value))

let session = 0
async function load() {
  const mine = ++session
  state.value = 'loading'
  try {
    // A draft from just before can still be on its way.
    await saving
    const params = { path: { id: props.id } }
    const { data: page } = await api.GET('/api/sophidora/1/pages/{id}/document', { params })
    const draft = page?.draftSavedAt ? (await api.GET('/api/sophidora/1/pages/{id}/draft', { params })).data : undefined
    if (mine !== session) return
    if (!page || (page.draftSavedAt && !draft)) throw new Error()
    const from = draft ?? { title: page.title, document: page.document, basedOn: page.version.number }
    title.value = from.title
    start.value = from.document
    basedOn.value = from.basedOn
    continued.value = draft?.savedAt
    behind.value = from.basedOn !== page.version.number
    note.value = problem.value = ''
    taken.value = undefined
    tried.value = pending.value = failed.value = kept.value = false
    if (!page.canEdit || !toEditor(from.document)) {
      state.value = 'refused'
      return
    }
    state.value = 'done'
    await nextTick()
    editor.value?.focus()
  } catch {
    if (mine === session) state.value = 'failed'
  }
}

// The draft. Only one request at a time, or an older text could arrive last.
const pending = ref(false)
const failed = ref(false)
const kept = ref(false)
let timer: number | undefined
let saving: Promise<void> | undefined
function changed() {
  pending.value = true
  timer ??= window.setTimeout(save, 2000)
}
async function save() {
  clearTimeout(timer)
  timer = undefined
  await saving
  if (!pending.value || busy.value || state.value !== 'done' || !editor.value) return
  pending.value = false
  const body = { basedOn: basedOn.value, title: title.value, document: editor.value.read() }
  saving = api.PUT('/api/sophidora/1/pages/{id}/draft', { params: { path: { id: props.id } }, body }).catch(() => ({ data: undefined })).then(({ data }) => {
    failed.value = !data
    if (data) kept.value = true
    else {
      pending.value = true
      timer ??= window.setTimeout(save, 10_000)
    }
  })
  await saving
}
useUnsaved(() => open.value && (pending.value || failed.value))
const status = computed(() => (failed.value ? t('edit.draftFailed') : pending.value ? t('edit.draftSaving') : kept.value ? t('edit.draftSaved') : ''))
watch(open, async (isOpen) => {
  if (isOpen) return load()
  if (state.value !== 'done') return
  // The text is still there until this has read it.
  await save()
  clearTimeout(timer)
  timer = undefined
  session++
  state.value = 'loading'
  emit('closed')
}, { immediate: true })

const error = computed(() => {
  if (!tried.value) return ''
  if (!title.value.trim()) return t('page.titleMissing')
  return title.value === taken.value ? t('page.titleTaken') : ''
})
/** What someone else published meanwhile, and what they started from. */
const conflict = shallowRef<{ before: Schemas['PageDocument']; after: Schemas['PageDocument']; name?: string }>()
const conflictOpen = ref(false)

async function publish() {
  tried.value = true
  if (busy.value || state.value !== 'done') return
  if (error.value) return focusError('#edit-form')
  busy.value = true
  problem.value = ''
  clearTimeout(timer)
  timer = undefined
  await editor.value!.uploaded()
  // The server throws the draft away. One that arrives later would bring it back.
  await saving
  const params = { path: { id: props.id } }
  const body = { basedOn: basedOn.value, title: title.value, document: editor.value!.read(), message: note.value }
  const reply = await api.PUT('/api/sophidora/1/pages/{id}/document', { params, body }).catch(() => ({ data: undefined, error: undefined, response: undefined }))
  if (reply.data) {
    pending.value = failed.value = false
    state.value = 'loading'
    session++
    busy.value = false
    conflictOpen.value = open.value = false
    emit('published')
    return
  }
  if (reply.response?.status === 409) await showConflict()
  else if (reply.error?.error.fields?.title) {
    taken.value = title.value
    conflictOpen.value = false
    await focusError('#edit-form')
  } else problem.value = t(reply.response?.status === 400 ? 'edit.notStored' : 'error.connection')
  busy.value = false
  // Whatever wasn't published has to be in the draft.
  changed()
}
async function showConflict() {
  const get = (number: number) => api.GET('/api/sophidora/1/pages/{id}/versions/{number}/document', { params: { path: { id: props.id, number } } })
  try {
    const { data: newest } = await api.GET('/api/sophidora/1/pages/{id}/document', { params: { path: { id: props.id } } })
    const { data: before } = await get(basedOn.value)
    if (!newest || !before) throw new Error()
    conflict.value = { before, after: newest, name: await nameOf(newest.version.authorId) }
    behind.value = conflictOpen.value = true
  } catch {
    problem.value = t('error.connection')
  }
}
/** They have seen what the other person changed, so their text follows that version now. */
function publishAnyway() {
  basedOn.value = conflict.value!.after.version.number
  void publish()
}

const discarding = ref(false)
async function discard() {
  if (busy.value) return
  busy.value = true
  clearTimeout(timer)
  timer = undefined
  await saving
  const { response } = await api.DELETE('/api/sophidora/1/pages/{id}/draft', { params: { path: { id: props.id } } }).catch(() => ({ response: undefined }))
  busy.value = false
  if (!response?.ok) {
    problem.value = t('error.connection')
    return
  }
  pending.value = failed.value = false
  discarding.value = open.value = false
}
</script>

<template>
  <AppDialog v-model:open="open" large :title="t('edit.title')" :dirty="failed || uploading">
    <LoadingSpinner v-if="state === 'loading'" />
    <EmptyState v-else-if="state === 'failed'" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
    <EmptyState v-else-if="state === 'refused'" :title="t('edit.refused')" />
    <template v-else>
      <p v-if="continued" class="mb-4 rounded bg-tag px-3 py-2">{{ t('edit.continued', { date: date(continued) }) }}</p>
      <p v-if="behind" class="mb-4 rounded border border-accent px-3 py-2">{{ t('edit.behind') }}</p>
      <form id="edit-form" novalidate @submit.prevent="publish">
        <FormField :label="t('page.title')" :error="error"><TextInput v-model="title" maxlength="255" dir="auto" autocomplete="off" :readonly="busy" @input="changed" /></FormField>
        <FormField :label="t('edit.text')"><RichTextEditor ref="editor" :page="id" :document="start!" :busy="busy" @change="changed" @uploading="uploading = $event" /></FormField>
        <FormField :label="t('edit.note')" :hint="t('edit.noteHint')"><TextInput v-model="note" maxlength="500" dir="auto" autocomplete="off" :readonly="busy" /></FormField>
      </form>
    </template>
    <AppDialog v-model:open="conflictOpen" wide :title="t('edit.conflict')">
      <template v-if="conflict">
        <p class="mb-2"><i18n-t keypath="edit.conflictText" scope="global"><template #name><bdi>{{ conflict.name ?? '?' }}</bdi></template></i18n-t></p>
        <h3 class="mt-4 mb-2 font-bold">{{ t('edit.theirChanges') }}</h3>
        <ChangeList :before="conflict.before" :after="conflict.after" />
      </template>
      <template #footer="{ close }">
        <AppButton @click="close">{{ t('dialog.keepEditing') }}</AppButton>
        <AppButton variant="danger" :aria-busy="busy" @click="publishAnyway">{{ t(busy ? 'state.loading' : 'edit.publishMine') }}</AppButton>
      </template>
    </AppDialog>
    <AppDialog v-model:open="discarding" :title="t('edit.discardQuestion')">
      <p>{{ t('edit.discardText') }}</p>
      <template #footer="{ close }">
        <AppButton @click="close">{{ t('dialog.keepEditing') }}</AppButton>
        <AppButton variant="danger" :aria-busy="busy" @click="discard">{{ t(busy ? 'state.loading' : 'edit.discard') }}</AppButton>
      </template>
    </AppDialog>
    <template v-if="state === 'done'" #footer="{ close }">
      <div class="min-w-0 grow">
        <p role="status" class="text-sm" :class="failed ? 'font-bold text-accent' : 'text-muted'">{{ status }}</p>
        <div role="alert"><p v-if="problem" class="font-bold text-accent">{{ problem }}</p></div>
      </div>
      <AppButton v-if="continued || kept || pending" @click="discarding = true">{{ t('edit.discard') }}</AppButton>
      <AppButton @click="close">{{ t('action.close') }}</AppButton>
      <AppButton type="submit" form="edit-form" variant="primary" :aria-busy="busy">{{ t(busy ? 'state.loading' : 'edit.publish') }}</AppButton>
    </template>
  </AppDialog>
</template>
