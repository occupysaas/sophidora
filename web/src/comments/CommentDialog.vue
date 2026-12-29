<script setup lang="ts">
import { computed, nextTick, ref, shallowRef, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import RichTextEditor from '../richtext/RichTextEditor.vue'
import { toEditor } from '../richtext/schema'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import { isEmpty, type Comment, type Draft } from './comments'

// Writes a comment or a reply, or changes the text of one.
const props = defineProps<{ page: string; draft: Draft; canAddFiles: boolean }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ saved: [comment: Comment] }>()
const { t } = useI18n()
const editor = useTemplateRef('editor')
const start = shallowRef<Schemas['Document']>({ type: 'doc', content: [] })
const readable = ref(true)
const changed = ref(false)
const uploading = ref(false)
const busy = ref(false)
const error = ref('')
const problem = ref('')
const title = computed(() => t(props.draft.change ? 'comment.edit' : props.draft.replyTo ? 'comment.reply' : 'comment.write'))

watch(open, async (isOpen) => {
  if (!isOpen) return
  start.value = props.draft.change?.document ?? { type: 'doc', content: [] }
  readable.value = !!toEditor(start.value)
  changed.value = uploading.value = false
  error.value = problem.value = ''
  // First the dialog opens, which has a place of its own for the focus.
  await nextTick()
  await nextTick()
  editor.value?.focus()
}, { immediate: true })

async function save() {
  if (busy.value || !editor.value) return
  busy.value = true
  problem.value = ''
  await editor.value.uploaded()
  const document = editor.value.read()
  if (isEmpty(document)) {
    busy.value = false
    error.value = t('comment.empty')
    await nextTick()
    editor.value.focus()
    return
  }
  const { change, replyTo, kind, selection } = props.draft
  const { data, response } = await (change
    ? api.PUT('/api/sophidora/1/comments/{id}', { params: { path: { id: change.id } }, body: { basedOn: change.version, document } })
    : api.POST('/api/sophidora/1/pages/{id}/comments', { params: { path: { id: props.page } }, body: { kind, document, ...(replyTo ? { parentId: replyTo.id } : { selection }) } })
  ).catch(() => ({ data: undefined, response: undefined }))
  busy.value = false
  if (data) {
    open.value = false
    emit('saved', data)
    return
  }
  const old = change ? 'comment.old' : 'comment.textChanged'
  problem.value = t(response?.status === 409 ? old : response?.status === 400 ? 'edit.notStored' : response?.status === 404 ? 'comment.missing' : 'error.connection')
}
</script>

<template>
  <AppDialog v-model:open="open" wide :title="title" :dirty="changed || uploading">
    <template v-if="open">
      <EmptyState v-if="!readable" :title="t('comment.refused')" />
      <form v-else id="comment-form" novalidate @submit.prevent="save">
        <blockquote v-if="draft.selection" class="mb-4 border-s-4 border-selected-rule ps-3 whitespace-pre-line wrap-anywhere" dir="auto">{{ draft.selection.text.replaceAll('\ufffc', '…') }}</blockquote>
        <FormField :label="t('comment.text')" :error="error">
          <RichTextEditor ref="editor" :document="start" :page="page" :busy="busy" :no-files="!canAddFiles" @change="changed = true; error = ''" @uploading="uploading = $event" />
        </FormField>
      </form>
    </template>
    <template v-if="readable" #footer="{ close }">
      <div role="alert" class="min-w-0 grow"><p v-if="problem" class="font-bold text-accent">{{ problem }}</p></div>
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton type="submit" form="comment-form" variant="primary" :aria-busy="busy">{{ t(busy ? 'state.loading' : 'action.save') }}</AppButton>
    </template>
  </AppDialog>
</template>
