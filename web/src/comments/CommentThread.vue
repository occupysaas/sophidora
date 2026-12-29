<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api/client'
import AppButton from '../ui/AppButton.vue'
import type { Comment, Draft, Thread } from './comments'
import CommentItem from './CommentItem.vue'

// A comment with its replies. The first replies come with it.
const props = defineProps<{ thread: Thread; canComment: boolean }>()
const emit = defineEmits<{ write: [draft: Draft]; delete: [comment: Comment]; resolved: [] }>()
const { t } = useI18n()
const replies = ref<Comment[]>([])
const more = ref(false)
const busy = ref(false)
const failed = ref(false)
watch(() => props.thread, (thread) => {
  replies.value = thread.replies
  more.value = thread.moreReplies
  failed.value = false
}, { immediate: true })

async function loadMore() {
  if (busy.value) return
  busy.value = true
  const thread = props.thread
  const { data } = await api.GET('/api/sophidora/1/comments/{id}/replies', { params: { path: { id: thread.comment.id }, query: { after: replies.value.at(-1)?.id } } }).catch(() => ({ data: undefined }))
  busy.value = false
  if (thread !== props.thread) return
  failed.value = !data
  if (!data) return
  replies.value = [...replies.value, ...data.results]
  more.value = data.more
}
async function resolve(resolved: boolean) {
  if (busy.value) return
  busy.value = true
  const { data } = await api.PUT('/api/sophidora/1/comments/{id}/resolution', { params: { path: { id: props.thread.comment.id } }, body: { resolved } }).catch(() => ({ data: undefined }))
  busy.value = false
  failed.value = !data
  if (data) emit('resolved')
}
</script>

<template>
  <div>
    <template v-if="thread.comment.kind === 'inline'">
      <blockquote class="border-s-4 border-selected-rule ps-3 whitespace-pre-line wrap-anywhere" dir="auto">{{ thread.comment.selection?.replaceAll('\ufffc', '…') }}</blockquote>
      <p v-if="!thread.comment.anchored" class="mt-1 text-sm text-muted">{{ t('comment.gone') }}</p>
      <p v-if="thread.comment.resolved" class="mt-2 w-fit rounded bg-tag px-3 py-1 text-sm font-bold">{{ t('comment.isResolved') }}</p>
    </template>
    <CommentItem :comment="thread.comment" @change="emit('write', { kind: thread.comment.kind, change: thread.comment })" @delete="emit('delete', thread.comment)" />
    <ul v-if="replies.length" role="list" :aria-label="t('comment.replies')" class="mt-2 grid gap-2 border-s-4 border-hair ps-4">
      <li v-for="r in replies" :key="r.id"><CommentItem :comment="r" @change="emit('write', { kind: r.kind, change: r })" @delete="emit('delete', r)" /></li>
    </ul>
    <div v-if="canComment || more" class="mt-3 flex flex-wrap gap-2">
      <AppButton v-if="more" :aria-busy="busy" @click="loadMore">{{ t('comment.more') }}</AppButton>
      <AppButton v-if="canComment" @click="emit('write', { kind: thread.comment.kind, replyTo: thread.comment })">{{ t('comment.reply') }}</AppButton>
      <AppButton v-if="canComment && thread.comment.kind === 'inline'" :aria-busy="busy" @click="resolve(!thread.comment.resolved)">{{ t(thread.comment.resolved ? 'comment.reopen' : 'comment.resolve') }}</AppButton>
    </div>
    <div role="alert"><p v-if="failed" class="mt-2 font-bold text-accent">{{ t('error.connection') }}</p></div>
  </div>
</template>
