<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, type Schemas } from '../api/client'
import AppButton from '../ui/AppButton.vue'
import { useCursorList } from '../ui/cursorList'
import EmptyState from '../ui/EmptyState.vue'
import ListPager from '../ui/ListPager.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import TabList from '../ui/TabList.vue'
import TabPanel from '../ui/TabPanel.vue'
import { useTabs } from '../ui/tabs'
import SpaceDialog from './SpaceDialog.vue'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const creating = ref(false)

// In the address, so that going back from a space opens the same tab.
const status = computed<string>({
  get: () => (route.query.status === 'archived' ? 'archived' : 'current'),
  set: (key) => void router.replace({ query: key === 'archived' ? { status: key } : {} }),
})
const tabs = computed(() => [{ key: 'current', label: t('spaces.current') }, { key: 'archived', label: t('spaces.archived') }])
useTabs(() => tabs.value, status)

const list = useCursorList<Schemas['Space']>(async (cursor) => {
  const query = { status: status.value as Schemas['SpaceStatus'], sort: 'name', limit: 50, 'description-format': 'plain', cursor } as const
  return (await api.GET('/wiki/api/v2/spaces', { params: { query } })).data
})
// Not when the page is left, which also changes the address.
watch(status, () => route.path === '/spaces' && list.restart(), { immediate: true })
const show = (space: Schemas['Space']) => router.push(space._links.webui)
</script>

<template>
  <PageHeader :title="t('nav.spaces')"><AppButton variant="primary" @click="creating = true">{{ t('spaces.create') }}</AppButton></PageHeader>
  <TabList :label="t('spaces.show')" />
  <TabPanel v-for="tab in tabs" :key="tab.key" :tab="tab.key" class="pt-6">
    <template v-if="tab.key === status">
      <LoadingSpinner v-if="list.state === 'loading'" />
      <EmptyState v-else-if="list.state === 'failed'" :title="t('error.title')" :text="t('error.text')"><AppButton @click="list.reload">{{ t('error.retry') }}</AppButton></EmptyState>
      <EmptyState v-else-if="list.items.length === 0" :title="t(status === 'archived' ? 'spaces.noArchived' : 'spaces.empty')" />
      <ul v-else class="divide-y divide-hair border-y border-hair">
        <li v-for="space in list.items" :key="space.id" class="py-3">
          <RouterLink :to="space._links.webui" class="inline-flex min-h-11 max-w-full flex-wrap items-center gap-x-3 font-bold hover:underline">
            <bdi class="min-w-0 text-lg wrap-anywhere">{{ space.name }}</bdi>
            <bdi class="min-w-0 rounded bg-tag px-2 text-sm wrap-anywhere">{{ space.key }}</bdi>
          </RouterLink>
          <p v-if="space.description.plain?.value" dir="auto" class="line-clamp-2 max-w-prose text-muted wrap-anywhere">{{ space.description.plain.value }}</p>
        </li>
      </ul>
      <ListPager :list="list" />
    </template>
  </TabPanel>
  <SpaceDialog v-model:open="creating" @saved="show" />
</template>
