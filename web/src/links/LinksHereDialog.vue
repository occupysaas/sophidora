<script setup lang="ts">
import { useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import { useCursorList } from '../ui/cursorList'
import EmptyState from '../ui/EmptyState.vue'
import ListPager from '../ui/ListPager.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'

const props = defineProps<{ page: Schemas['Page'] }>()
const open = defineModel<boolean>('open', { required: true })
const { t } = useI18n()
const root = useTemplateRef<HTMLElement>('root')
const list = useCursorList<Schemas['PageInSpace']>(async (cursor) => (await api.GET('/api/sophidora/1/pages/{id}/links-here', { params: { path: { id: props.page.id }, query: { limit: 25, cursor } } })).data, () => root.value)
watch(open, (now) => now && void list.restart())
</script>

<template>
  <AppDialog v-model:open="open" :title="t('links.here')">
    <div ref="root" tabindex="-1">
      <LoadingSpinner v-if="list.state === 'loading'" />
      <EmptyState v-else-if="list.state === 'failed'" :title="t('error.title')" :text="t('error.text')"><AppButton @click="list.reload">{{ t('error.retry') }}</AppButton></EmptyState>
      <EmptyState v-else-if="!list.items.length" :title="t('links.none')" />
      <ul v-else role="list" class="divide-y divide-hair">
        <li v-for="p in list.items" :key="p.id" class="py-2 wrap-anywhere">
          <RouterLink :to="`/pages/${p.id}`" class="inline-block py-1 font-bold hover:underline" @click="open = false"><bdi>{{ p.title }}</bdi></RouterLink>
          <p class="text-sm text-muted"><bdi>{{ p.spaceName }}</bdi></p>
        </li>
      </ul>
      <ListPager :list="list" />
    </div>
  </AppDialog>
</template>
