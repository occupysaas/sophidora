<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { api, type Schemas } from '../api/client'
import { useTreeStore } from '../stores/tree'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import NewTemplateDialog from './NewTemplateDialog.vue'
import TemplateDialog from './TemplateDialog.vue'

// The templates of the space in the address, or without one those of the server.
const { t } = useI18n()
const route = useRoute()
const tree = useTreeStore()
const space = ref<Schemas['Space']>()
const found = ref<Schemas['TemplateList']>()
const state = ref<'loading' | 'missing' | 'failed' | 'done'>('loading')
const creating = ref(false)
const editing = ref(false)
const chosen = ref('')
const key = computed(() => (route.params.key === undefined ? undefined : String(route.params.key)))

let latest = 0
async function load() {
  const mine = ++latest
  try {
    const spaces = key.value === undefined ? undefined : await api.GET('/wiki/api/v2/spaces', { params: { query: { keys: [key.value] } } })
    if (mine !== latest) return
    if (spaces && !spaces.data) throw new Error()
    space.value = spaces?.data?.results[0]
    if (space.value) tree.show(space.value)
    if (spaces && !space.value) {
      state.value = 'missing'
      return
    }
    const { data } = await api.GET('/api/sophidora/1/templates', { params: { query: { spaceId: space.value?.id } } })
    if (mine !== latest) return
    if (!data) throw new Error()
    found.value = data
    state.value = 'done'
  } catch {
    if (mine === latest) state.value = 'failed'
  }
}
watch(() => route.path, (path) => {
  if (!path.endsWith('/templates')) return // the page is being left
  state.value = 'loading'
  void load()
}, { immediate: true })
function edit(id: string) {
  chosen.value = id
  editing.value = true
}
function created(template: Schemas['Template']) {
  void load()
  edit(template.id)
}
</script>

<template>
  <p v-if="space" class="mb-2 text-sm text-muted"><RouterLink :to="space._links.webui" class="inline-block py-1 wrap-anywhere hover:underline"><bdi>{{ space.name }}</bdi></RouterLink></p>
  <PageHeader :title="t('templates.title')"><AppButton v-if="state === 'done' && found!.canChange" variant="primary" @click="creating = true">{{ t('templates.create') }}</AppButton></PageHeader>
  <LoadingSpinner v-if="state === 'loading'" />
  <EmptyState v-else-if="state === 'missing'" :title="t('notFound.text')"><AppButton to="/spaces">{{ t('home.open') }}</AppButton></EmptyState>
  <EmptyState v-else-if="state === 'failed'" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
  <template v-else>
    <p class="mb-6 max-w-prose text-muted">{{ t(space ? 'templates.spaceText' : 'templates.serverText') }}</p>
    <EmptyState v-if="!found!.results.length" :title="t('templates.none')" />
    <ul v-else role="list" class="divide-y divide-hair border-y border-hair">
      <li v-for="o in found!.results" :key="o.id">
        <button v-if="found!.canChange" type="button" class="min-h-11 w-full cursor-pointer px-2 py-3 text-start font-bold wrap-anywhere hover:bg-tag focus-visible:-outline-offset-3" @click="edit(o.id)"><bdi>{{ o.name }}</bdi></button>
        <p v-else class="px-2 py-3 font-bold wrap-anywhere"><bdi>{{ o.name }}</bdi></p>
      </li>
    </ul>
    <NewTemplateDialog v-if="found!.canChange" v-model:open="creating" :space="space?.id" @created="created" />
    <TemplateDialog v-if="chosen" :id="chosen" v-model:open="editing" @changed="load" />
  </template>
</template>
