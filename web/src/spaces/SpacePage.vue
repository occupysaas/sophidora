<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { api, type Schemas } from '../api/client'
import { nameOf } from '../app/people'
import PermissionsDialog from '../permissions/PermissionsDialog.vue'
import { useTreeStore } from '../stores/tree'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import SpaceDialog from './SpaceDialog.vue'

const { t, locale } = useI18n()
const route = useRoute()
const tree = useTreeStore()
const space = ref<Schemas['Space']>()
const owner = ref<string>()
const state = ref<'loading' | 'missing' | 'failed' | 'done'>('loading')
const editing = ref(false)
const sharing = ref(false)
const busy = ref(false)
const failed = ref(false)
// The server decides. This only hides buttons that it would refuse.
const canAdminister = ref(false)

const rightsIn = (id: string) => api.GET('/api/sophidora/1/spaces/{id}/rights', { params: { path: { id } } }).catch(() => ({ data: undefined, response: undefined }))
/** Someone can take away their own rights. */
async function checkRights() {
  const { data, response } = await rightsIn(space.value!.id)
  if (response?.status === 404) void load()
  else if (data) canAdminister.value = data.rights.includes('administer')
}
let latest = 0
async function load() {
  const mine = ++latest
  state.value = 'loading'
  failed.value = false
  const query = { keys: [String(route.params.key)], 'description-format': 'plain' as const }
  const { data } = await api.GET('/wiki/api/v2/spaces', { params: { query } }).catch(() => ({ data: undefined }))
  const found = data?.results[0]
  const [name, rights] = found ? await Promise.all([nameOf(found.spaceOwnerId), rightsIn(found.id)]) : []
  if (mine !== latest) return
  canAdminister.value = !!rights?.data?.rights.includes('administer')
  space.value = found
  owner.value = name
  if (found) tree.show(found)
  state.value = found ? 'done' : data ? 'missing' : 'failed'
}
watch(() => route.params.key, (key) => key !== undefined && load(), { immediate: true })
// After the app has set the title from the route.
watch([space, locale], () => {
  if (space.value) document.title = `${space.value.name} · Sophidora`
}, { flush: 'post' })

const watching = ref<boolean>()
/** Without `to` it only asks. */
async function watchSpace(to?: boolean) {
  const id = space.value!.id
  const params = { path: { id } }
  const { data } = await (to === undefined ? api.GET('/api/sophidora/1/spaces/{id}/watch', { params }) : api.PUT('/api/sophidora/1/spaces/{id}/watch', { params, body: { watching: to } })).catch(() => ({ data: undefined }))
  if (id !== space.value?.id) return
  if (data) watching.value = data.watching
  if (to !== undefined) failed.value = !data
}
watch(() => space.value?.id, (id) => {
  watching.value = undefined
  if (id) void watchSpace()
})

async function setStatus(status: Schemas['SpaceStatus']) {
  if (busy.value || !space.value) return
  busy.value = true
  failed.value = false
  const { data } = await api.PUT('/api/sophidora/1/spaces/{id}', { params: { path: { id: space.value.id } }, body: { status } }).catch(() => ({ data: undefined }))
  busy.value = false
  if (data) space.value.status = data.status
  else failed.value = true
}
</script>

<template>
  <PageHeader :title="state === 'done' ? space!.name : t(state === 'missing' ? 'notFound.title' : 'space.title')" :plain="state === 'done'">
    <template v-if="state === 'done' && canAdminister">
      <AppButton @click="editing = true">{{ t('action.edit') }}</AppButton>
      <AppButton @click="sharing = true">{{ t('permission.title') }}</AppButton>
      <AppButton :aria-busy="busy" @click="setStatus(space!.status === 'archived' ? 'current' : 'archived')">{{ t(busy ? 'state.loading' : space!.status === 'archived' ? 'space.restore' : 'space.archive') }}</AppButton>
    </template>
    <AppButton v-if="state === 'done' && watching !== undefined" @click="watchSpace(!watching)">{{ t(watching ? 'watch.stopSpace' : 'watch.space') }}</AppButton>
  </PageHeader>
  <LoadingSpinner v-if="state === 'loading'" />
  <EmptyState v-else-if="state === 'missing'" :title="t('notFound.text')"><AppButton to="/spaces">{{ t('home.open') }}</AppButton></EmptyState>
  <EmptyState v-else-if="state === 'failed'" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
  <template v-else>
    <div role="alert"><p v-if="failed" class="mb-4 font-bold text-accent">{{ t('error.connection') }}</p></div>
    <p role="status"><span v-if="space!.status === 'archived'" class="mb-4 inline-block rounded bg-tag px-3 py-1 font-bold">{{ t('space.archived') }}</span></p>
    <p v-if="space!.description.plain?.value" dir="auto" class="mb-6 max-w-prose whitespace-pre-line wrap-anywhere">{{ space!.description.plain.value }}</p>
    <dl class="mb-6 flex flex-wrap gap-x-12 gap-y-4">
      <div class="min-w-0"><dt class="text-muted">{{ t('space.key') }}</dt><dd class="font-bold wrap-anywhere"><bdi>{{ space!.key }}</bdi></dd></div>
      <div v-if="owner" class="min-w-0"><dt class="text-muted">{{ t('space.owner') }}</dt><dd class="font-bold wrap-anywhere"><bdi>{{ owner }}</bdi></dd></div>
    </dl>
    <div class="flex flex-wrap gap-2">
      <AppButton v-if="space!.homepageId" :to="`/pages/${space!.homepageId}`">{{ t('space.openHome') }}</AppButton>
      <AppButton :to="`/spaces/${space!.key}/templates`">{{ t('templates.title') }}</AppButton>
      <AppButton :to="`/spaces/${space!.key}/removed`">{{ t('removed.title') }}</AppButton>
    </div>
    <SpaceDialog v-model:open="editing" :space="space" :owner="owner" @saved="load" />
    <PermissionsDialog v-if="canAdminister" v-model:open="sharing" :space="space!.id" @changed="checkRights" />
  </template>
</template>
