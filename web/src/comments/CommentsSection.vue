<script setup lang="ts">
import { computed, defineAsyncComponent, nextTick, ref, shallowRef, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, type Schemas } from '../api/client'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import { useCursorList } from '../ui/cursorList'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import ListPager from '../ui/ListPager.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import SelectInput from '../ui/SelectInput.vue'
import TabList from '../ui/TabList.vue'
import TabPanel from '../ui/TabPanel.vue'
import { useTabs } from '../ui/tabs'
import type { Comment, Draft, Thread } from './comments'
import CommentThread from './CommentThread.vue'

// The comments under a page. `?comment=` in the address opens the thread with
// that comment, which is also what a click on a commented text does.
const props = defineProps<{ page: string; canComment: boolean; canAddFiles: boolean }>()
/** The comments on the text aren't the same any more. */
const emit = defineEmits<{ marked: [] }>()
const CommentDialog = defineAsyncComponent(() => import('./CommentDialog.vue'))
const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const heading = useTemplateRef<HTMLElement>('heading')

const kind = ref('footer')
useTabs(() => [{ key: 'footer', label: t('comment.onPage') }, { key: 'inline', label: t('comment.onText') }], kind)
const resolution = ref('open')
const states = computed(() => [{ value: 'open', label: t('comment.open') }, { value: 'resolved', label: t('comment.resolved') }])
const of = (kind: Comment['kind']) => useCursorList<Thread>(async (cursor) =>
  (await api.GET('/api/sophidora/1/pages/{id}/comments', { params: { path: { id: props.page }, query: { kind, cursor, ...(kind === 'inline' && { state: resolution.value as 'open' | 'resolved' }) } } })).data, () => heading.value)
const lists = { footer: of('footer'), inline: of('inline') }
const loaded = new Set<string>()
watch(kind, (now) => {
  if (loaded.has(now)) return
  loaded.add(now)
  void lists[now as Comment['kind']].restart()
}, { immediate: true })
watch(resolution, () => lists.inline.restart())

const threadOpen = ref(false)
const thread = shallowRef<Thread>()
const threadState = ref<'loading' | 'failed' | 'missing' | 'done'>('loading')
const asked = computed(() => (typeof route.query.comment === 'string' && /^[1-9]\d{0,17}$/.test(route.query.comment) ? route.query.comment : undefined))
let latest = 0
async function loadThread(quietly = false) {
  const mine = ++latest
  if (!quietly) threadState.value = 'loading'
  const { data, response } = await api.GET('/api/sophidora/1/pages/{id}/comments', { params: { path: { id: props.page }, query: { comment: asked.value } } }).catch(() => ({ data: undefined, response: undefined }))
  if (mine !== latest) return
  thread.value = data?.results[0]
  threadState.value = thread.value ? 'done' : data || response?.status === 404 ? 'missing' : 'failed'
}
watch(asked, (id) => {
  threadOpen.value = !!id
  if (id) void loadThread()
}, { immediate: true })
watch(threadOpen, (isOpen) => {
  if (!isOpen && asked.value) void router.replace({ query: { ...route.query, comment: undefined } })
})

const draft = shallowRef<Draft>()
const writing = ref(false)
function write(what: Draft) {
  draft.value = what
  writing.value = true
}
defineExpose({ write: (selection: Schemas['TextSelection']) => write({ kind: 'inline', selection }) })

async function changed(kind: Comment['kind'], first: boolean) {
  if (loaded.has(kind)) await lists[kind][first ? 'restart' : 'reload']()
  if (threadOpen.value) await loadThread(true)
  if (kind === 'inline') emit('marked')
}
function saved(comment: Comment) {
  const added = !draft.value!.change && !draft.value!.replyTo
  if (added && comment.kind === 'inline') {
    kind.value = 'inline'
    resolution.value = 'open'
  }
  void changed(comment.kind, added)
}

const gone = shallowRef<Comment>()
const deleting = ref(false)
const busy = ref(false)
const failed = ref(false)
function askDelete(comment: Comment) {
  gone.value = comment
  failed.value = false
  deleting.value = true
}
async function remove() {
  if (busy.value) return
  busy.value = true
  const { id, kind, parentId } = gone.value!
  const params = { path: { id } }
  const { response } = await (kind === 'inline' ? api.DELETE('/wiki/api/v2/inline-comments/{id}', { params }) : api.DELETE('/wiki/api/v2/footer-comments/{id}', { params })).catch(() => ({ response: undefined }))
  busy.value = false
  failed.value = !response || (!response.ok && response.status !== 404)
  if (failed.value) return
  deleting.value = false
  if (!parentId || id === asked.value) threadOpen.value = false
  await changed(kind, false)
  await nextTick()
  // The button that opened the question is gone.
  if (!threadOpen.value) heading.value?.focus()
}
</script>

<template>
  <section class="mt-12 border-t border-rule pt-6" aria-labelledby="comments-title">
    <h2 id="comments-title" ref="heading" tabindex="-1" class="mb-3 text-xl outline-none">{{ t('comment.title') }}</h2>
    <TabList :label="t('comment.title')" />
    <TabPanel v-for="k in (['footer', 'inline'] as const)" :key="k" :tab="k" class="pt-4">
      <AppButton v-if="canComment && k === 'footer'" class="mb-4" @click="write({ kind: 'footer' })">{{ t('comment.write') }}</AppButton>
      <template v-if="k === 'inline'">
        <p v-if="canComment" class="mb-4 text-muted">{{ t('comment.selectHint') }}</p>
        <FormField class="max-w-56" :label="t('history.show')"><SelectInput v-model="resolution" :options="states" /></FormField>
      </template>
      <LoadingSpinner v-if="lists[k].state === 'loading' && !lists[k].items.length" />
      <EmptyState v-else-if="lists[k].state === 'failed'" quiet :title="t('error.title')" :text="t('error.text')"><AppButton @click="lists[k].reload">{{ t('error.retry') }}</AppButton></EmptyState>
      <EmptyState v-else-if="!lists[k].items.length" quiet :title="t(k === 'footer' ? 'comment.none' : resolution === 'open' ? 'comment.noneOpen' : 'comment.noneResolved')" />
      <ul v-else role="list" class="border-t border-hair">
        <li v-for="one in lists[k].items" :key="one.comment.id" class="border-b border-hair py-4">
          <CommentThread :thread="one" :can-comment="canComment" @write="write" @delete="askDelete" @resolved="changed('inline', false)" />
        </li>
      </ul>
      <ListPager :list="lists[k]" />
    </TabPanel>

    <AppDialog v-model:open="threadOpen" wide :title="t('comment.text')">
      <LoadingSpinner v-if="threadState === 'loading'" />
      <EmptyState v-else-if="threadState === 'failed'" :title="t('error.title')" :text="t('error.text')"><AppButton @click="loadThread()">{{ t('error.retry') }}</AppButton></EmptyState>
      <EmptyState v-else-if="threadState === 'missing'" :title="t('comment.missing')" />
      <CommentThread v-else :thread="thread!" :can-comment="canComment" @write="write" @delete="askDelete" @resolved="changed('inline', false)" />
    </AppDialog>
    <CommentDialog v-if="draft" v-model:open="writing" :page="page" :draft="draft" :can-add-files="canAddFiles" @saved="saved" />
    <AppDialog v-model:open="deleting" :title="t('comment.deleteQuestion')">
      <p>{{ t(gone?.parentId ? 'comment.deleteText' : 'comment.deleteAll') }}</p>
      <div role="alert"><p v-if="failed" class="mt-2 font-bold text-accent">{{ t('error.connection') }}</p></div>
      <template #footer="{ close }">
        <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
        <AppButton variant="danger" :aria-busy="busy" @click="remove">{{ t(busy ? 'state.loading' : 'comment.delete') }}</AppButton>
      </template>
    </AppDialog>
  </section>
</template>
