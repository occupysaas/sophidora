<script setup lang="ts">
import { ref, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { api, type Schemas } from '../api/client'
import { useTreeStore } from '../stores/tree'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import TabList from '../ui/TabList.vue'
import TabPanel from '../ui/TabPanel.vue'
import { useTabs } from '../ui/tabs'
import RemovedList from './RemovedList.vue'

// The pages of a space that are in its trash or its archive.
const { t } = useI18n()
const route = useRoute()
const tree = useTreeStore()
const space = ref<Schemas['Space']>()
const state = ref<'loading' | 'missing' | 'failed' | 'done'>('loading')
const archive = useTemplateRef<InstanceType<typeof RemovedList>>('archive')
useTabs(() => [{ key: 'trashed', label: t('removed.trash') }, { key: 'archived', label: t('removed.archived') }], ref(route.query.tab === 'archived' ? 'archived' : 'trashed'))

let latest = 0
async function load() {
  const mine = ++latest
  state.value = 'loading'
  const { data } = await api.GET('/wiki/api/v2/spaces', { params: { query: { keys: [String(route.params.key)] } } }).catch(() => ({ data: undefined }))
  if (mine !== latest) return
  space.value = data?.results[0]
  if (space.value) tree.show(space.value)
  state.value = space.value ? 'done' : data ? 'missing' : 'failed'
}
watch(() => route.params.key, (key) => key !== undefined && load(), { immediate: true })
</script>

<template>
  <p v-if="space" class="mb-2 text-sm text-muted"><RouterLink :to="space._links.webui" class="inline-block py-1 wrap-anywhere hover:underline"><bdi>{{ space.name }}</bdi></RouterLink></p>
  <PageHeader :title="t('removed.title')" />
  <LoadingSpinner v-if="state === 'loading'" />
  <EmptyState v-else-if="state === 'missing'" :title="t('notFound.text')"><AppButton to="/spaces">{{ t('home.open') }}</AppButton></EmptyState>
  <EmptyState v-else-if="state === 'failed'" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
  <template v-else>
    <TabList :label="t('removed.title')" />
    <TabPanel tab="trashed"><RemovedList :key="space!.id" :space="space!.id" status="trashed" @changed="archive?.restart()" /></TabPanel>
    <TabPanel tab="archived"><RemovedList ref="archive" :key="space!.id" :space="space!.id" status="archived" /></TabPanel>
  </template>
</template>
