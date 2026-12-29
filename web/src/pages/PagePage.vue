<script setup lang="ts">
import { computed, defineAsyncComponent, onUnmounted, ref, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, type Schemas } from '../api/client'
import { nameOf } from '../app/people'
import CommentedText from '../comments/CommentedText.vue'
import CommentsSection from '../comments/CommentsSection.vue'
import { fresh } from '../files/files'
import FilesDialog from '../files/FilesDialog.vue'
import HistoryDialog from '../history/HistoryDialog.vue'
import LabelsDialog from '../labels/LabelsDialog.vue'
import LinksHereDialog from '../links/LinksHereDialog.vue'
import RestrictionsDialog from '../permissions/RestrictionsDialog.vue'
import { useNewsStore } from '../stores/news'
import { useTreeStore } from '../stores/tree'
import AppButton from '../ui/AppButton.vue'
import ChoiceMenu from '../ui/ChoiceMenu.vue'
import EmptyState from '../ui/EmptyState.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import DeleteDialog from './DeleteDialog.vue'
import MoveDialog from './MoveDialog.vue'
import TitleDialog from './TitleDialog.vue'

// The editor is large, and most people only read.
const EditDialog = defineAsyncComponent(() => import('./EditDialog.vue'))

const { t, locale } = useI18n()
const route = useRoute()
const router = useRouter()
const tree = useTreeStore()
const page = ref<Schemas['Page']>()
const document_ = ref<Schemas['PageDocument']>()
const space = ref<Schemas['Space']>()
const above = ref<Schemas['Page'][]>([])
const editor = ref<string>()
const state = ref<'loading' | 'missing' | 'failed' | 'done'>('loading')
const asking = ref<'create' | 'copy' | 'rename'>('create')
const titleOpen = ref(false)
const moving = ref(false)
const deleting = ref(false)
const restricting = ref(false)
const history = ref(false)
const files = ref(false)
const linksHere = ref(false)
const labelling = ref(false)
const editing = ref(false)
const comments = useTemplateRef('comments')
/** Stays when the dialog closes, which still has to save the draft. */
const editorNeeded = ref(false)
function edit() {
  editorNeeded.value = editing.value = true
}

let latest = 0
async function load() {
  const mine = ++latest
  const id = String(route.params.id)
  // Only when another page opens. After a change the old text stays until the new one is there.
  if (page.value?.id !== id) state.value = 'loading'
  if (!/^[1-9]\d{0,17}$/.test(id)) {
    state.value = 'missing'
    return
  }
  try {
    const params = { path: { id } }
    const [own, text, ancestors] = await Promise.all([
      api.GET('/wiki/api/v2/pages/{id}', { params }),
      api.GET('/api/sophidora/1/pages/{id}/document', { params }),
      api.GET('/wiki/api/v2/pages/{id}/ancestors', { params: { ...params, query: { limit: 250 } } }),
    ])
    if (mine !== latest) return
    if (own.response.status === 404) {
      state.value = 'missing'
      return
    }
    if (!own.data || !text.data || !ancestors.data) throw new Error()
    const ids = ancestors.data.results.map((a) => a.id)
    const [names, around, name] = await Promise.all([
      ids.length ? api.GET('/wiki/api/v2/pages', { params: { query: { id: ids, limit: 250 } } }) : undefined,
      api.GET('/wiki/api/v2/spaces/{id}', { params: { path: { id: own.data.spaceId } } }),
      nameOf(own.data.version.authorId),
    ])
    if (mine !== latest) return
    if (!around.data || (names && !names.data)) throw new Error()
    page.value = own.data
    document_.value = text.data
    space.value = around.data
    editor.value = name
    // The home page usually has the name of the space, which is there already.
    above.value = ids.filter((a) => a !== around.data.homepageId).flatMap((a) => names?.data?.results.find((p) => p.id === a) ?? [])
    tree.show(around.data, id, ids)
    state.value = 'done'
    // A new page opens in the editor.
    if (route.query.edit !== undefined) {
      void router.replace({ query: {} })
      if (text.data.canEdit) edit()
    }
  } catch {
    if (mine === latest) state.value = 'failed'
  }
}
watch(() => route.params.id, (id) => id !== undefined && load(), { immediate: true })
onUnmounted(() => (tree.current = undefined))
watch([page, locale], () => {
  if (page.value) document.title = `${page.value.title} · Sophidora`
}, { flush: 'post' })

const date = (value: string) => new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(value))
const isHome = computed(() => space.value?.homepageId === page.value?.id)
const actions = computed(() => [
  { value: 'history' as const, label: t('history.title') },
  { value: 'files' as const, label: t('files.title') },
  { value: 'links' as const, label: t('links.here') },
  ...(watching.value === undefined ? [] : [{ value: 'watch' as const, label: t(watching.value ? 'watch.stopPage' : 'watch.page') }]),
  ...changes.value,
])
const changes = computed(() => [
  ...(document_.value?.canEdit ? [{ value: 'rename' as const, label: t('page.rename') }, { value: 'move' as const, label: t('page.move') }] : []),
  ...(document_.value?.canEdit ? [{ value: 'restrict' as const, label: t('restrict.title') }] : []),
  ...(document_.value?.canCreate ? [{ value: 'copy' as const, label: t('page.copy') }] : []),
  ...(isHome.value || !document_.value?.canDelete ? [] : [{ value: 'archive' as const, label: t('removed.archivePage') }, { value: 'delete' as const, label: t('page.delete') }]),
])
const news = useNewsStore()
const watching = ref<boolean>()
const said = ref('')
const watchFailed = ref(false)
/** Without `to` it only asks. */
async function watchPage(to?: boolean) {
  const id = page.value!.id
  const params = { path: { id } }
  const { data } = await (to === undefined ? api.GET('/api/sophidora/1/pages/{id}/watch', { params }) : api.PUT('/api/sophidora/1/pages/{id}/watch', { params, body: { watching: to } })).catch(() => ({ data: undefined }))
  if (id !== page.value?.id) return
  if (data) watching.value = data.watching
  if (to === undefined) return
  watchFailed.value = !data
  said.value = data ? t(data.watching ? 'watch.on' : 'watch.off') : ''
}
watch(() => page.value?.id, (id) => {
  watching.value = undefined
  said.value = ''
  watchFailed.value = false
  backProblem.value = ''
  if (!id) return
  void watchPage()
  void news.read({ pageId: id })
})
function ask(action: 'watch' | 'links' | 'files' | 'history' | 'create' | 'rename' | 'move' | 'copy' | 'restrict' | 'archive' | 'delete') {
  if (action === 'files') files.value = true
  else if (action === 'links') linksHere.value = true
  else if (action === 'watch') void watchPage(!watching.value)
  else if (action === 'history') history.value = true
  else if (action === 'move') moving.value = true
  else if (action === 'restrict') restricting.value = true
  else if (action === 'delete' || action === 'archive') {
    removing.value = action === 'delete' ? 'trashed' : 'archived'
    deleting.value = true
  }
  else {
    asking.value = action
    titleOpen.value = true
  }
}
function saved(result: Schemas['Page']) {
  tree.changed()
  if (result.id === page.value?.id) void load()
  else void router.push({ path: `/pages/${result.id}`, query: asking.value === 'create' ? { edit: '' } : {} })
}
function moved() {
  tree.changed()
  void load()
}
const removing = ref<Schemas['PageRemoval']['to']>('trashed')
const returning = ref(false)
const backProblem = ref('')
const gidoraProblem = ref('')
watch(() => route.query.gidora, (value) => {
  if (typeof value !== 'string' || !value) return
  gidoraProblem.value = t(value === 'denied' ? 'gidora.connectDenied' : 'gidora.connectFailed')
  const { gidora: _, ...rest } = route.query
  void router.replace({ query: rest })
}, { immediate: true })
async function bringBack() {
  if (returning.value) return
  returning.value = true
  const { response } = await api.POST('/api/sophidora/1/pages/{id}/bring-back', { params: { path: { id: page.value!.id } } }).catch(() => ({ response: undefined }))
  returning.value = false
  backProblem.value = response?.ok ? '' : t(response?.status === 400 ? 'removed.hiddenAbove' : response?.status === 403 ? 'removed.refused' : 'error.connection')
  if (response?.ok) moved()
}
function deleted() {
  tree.changed()
  void router.push(page.value!.parentId ? `/pages/${page.value!.parentId}` : space.value!._links.webui)
}
</script>

<template>
  <nav v-if="state === 'done'" :aria-label="t('page.path')" class="mb-2">
    <ol class="flex flex-wrap items-center text-sm text-muted">
      <li class="flex min-h-8 items-center"><RouterLink :to="space!._links.webui" class="py-1 wrap-anywhere hover:underline"><bdi>{{ space!.name }}</bdi></RouterLink></li>
      <li v-for="p in above" :key="p.id" class="flex min-h-8 items-center before:px-2 before:content-['/']"><RouterLink :to="`/pages/${p.id}`" class="py-1 wrap-anywhere hover:underline"><bdi>{{ p.title }}</bdi></RouterLink></li>
    </ol>
  </nav>
  <PageHeader :title="state === 'done' ? page!.title : t(state === 'missing' ? 'notFound.title' : 'page.page')" :plain="state === 'done'">
    <template v-if="state === 'done'">
      <AppButton v-if="document_!.canEdit" @click="edit">{{ t('action.edit') }}</AppButton>
      <AppButton v-if="document_!.canBringBack" :aria-busy="returning" @click="bringBack">{{ t('space.restore') }}</AppButton>
      <AppButton v-if="document_!.canCreate" @click="ask('create')">{{ t('page.create') }}</AppButton>
      <ChoiceMenu icon="more" :label="t('page.more')" :options="actions" @choose="ask" />
    </template>
  </PageHeader>
  <LoadingSpinner v-if="state === 'loading'" />
  <EmptyState v-else-if="state === 'missing'" :title="t('notFound.text')"><AppButton to="/spaces">{{ t('home.open') }}</AppButton></EmptyState>
  <EmptyState v-else-if="state === 'failed'" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
  <article v-else>
    <div role="alert"><p v-if="watchFailed || backProblem || gidoraProblem" class="mb-4 font-bold text-accent">{{ backProblem || gidoraProblem || t('error.connection') }}</p></div>
    <p role="status"><span v-if="said" class="mb-4 inline-block rounded bg-tag px-3 py-1 font-bold">{{ said }}</span></p>
    <p v-if="page!.status !== 'current'" class="mb-4 w-fit rounded bg-tag px-3 py-1 font-bold">{{ t(page!.status === 'trashed' ? 'page.trashed' : 'removed.isArchived') }}</p>
    <p v-if="document_!.restriction !== 'none'" class="mb-4 w-fit rounded bg-tag px-3 py-1 text-sm font-bold">{{ t(document_!.restriction === 'view' ? 'restrict.pageView' : 'restrict.pageEdit') }}</p>
    <p class="mb-6 text-sm text-muted"><i18n-t keypath="page.changed" scope="global"><template #name><bdi>{{ editor ?? '?' }}</bdi></template><template #date><bdi>{{ date(page!.version.createdAt) }}</bdi></template></i18n-t></p>
    <div v-if="document_!.labels.length || document_!.canEdit" class="mb-6 flex flex-wrap items-center gap-2">
      <ul v-if="document_!.labels.length" role="list" :aria-label="t('labels.title')" class="flex min-w-0 flex-wrap gap-2">
        <li v-for="l in document_!.labels" :key="l" class="min-w-0"><RouterLink :to="{ path: '/search', query: { label: l } }" class="inline-block max-w-full rounded bg-tag px-3 py-1 text-sm font-bold wrap-anywhere hover:underline"><bdi>{{ l }}</bdi></RouterLink></li>
      </ul>
      <AppButton v-if="document_!.canEdit" @click="labelling = true">{{ t(document_!.labels.length ? 'labels.change' : 'labels.addSome') }}</AppButton>
    </div>
    <p v-if="document_!.draftSavedAt && document_!.canEdit" class="mb-6 rounded bg-tag px-3 py-2">{{ t('page.draft', { date: date(document_!.draftSavedAt) }) }}</p>
    <CommentedText v-if="document_!.document.content.length" :key="fresh" :document="document_!" @open="router.replace({ query: { comment: $event } })" @write="comments?.write($event)" />
    <EmptyState v-else :title="t('page.empty')" />
    <CommentsSection v-if="page!.status !== 'trashed'" ref="comments" :key="page!.id" :page="page!.id" :can-comment="document_!.canComment" :can-add-files="document_!.canEdit" @marked="load" />
    <EditDialog v-if="editorNeeded" :id="page!.id" :key="page!.id" v-model:open="editing" @published="moved" @closed="load" />
    <TitleDialog v-model:open="titleOpen" :action="asking" :page="page!" @saved="saved" />
    <MoveDialog v-model:open="moving" :page="page!" @saved="moved" />
    <RestrictionsDialog v-model:open="restricting" :page="page!" @saved="moved" />
    <LabelsDialog v-model:open="labelling" :page="page!" :labels="document_!.labels" @saved="document_!.labels = $event" />
    <LinksHereDialog v-model:open="linksHere" :page="page!" />
    <FilesDialog v-model:open="files" :page="page!" :can-edit="document_!.canEdit" />
    <HistoryDialog v-model:open="history" :page="page!" :can-edit="document_!.canEdit" @restored="moved" />
    <DeleteDialog v-model:open="deleting" :page="page!" :to="removing" @deleted="deleted" />
  </article>
</template>
