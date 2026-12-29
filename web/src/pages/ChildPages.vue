<script setup lang="ts">
import { useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import AppButton from '../ui/AppButton.vue'
import { useCursorList } from '../ui/cursorList'
import ListPager from '../ui/ListPager.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'

// The pages directly below one, as a block in its text.
const props = defineProps<{ page: string }>()
const { t } = useI18n()
const root = useTemplateRef<HTMLElement>('root')
const list = useCursorList<Schemas['Children']['results'][number]>(async (cursor) => (await api.GET('/wiki/api/v2/pages/{id}/direct-children', { params: { path: { id: props.page }, query: { limit: 100, cursor } } })).data, () => root.value)
void list.restart()
</script>

<template>
  <nav ref="root" tabindex="-1" :aria-label="t('blocks.children')">
    <LoadingSpinner v-if="list.state === 'loading'" />
    <p v-else-if="list.state === 'failed'">{{ t('error.title') }} <AppButton @click="list.reload">{{ t('error.retry') }}</AppButton></p>
    <p v-else-if="!list.items.length" class="text-muted">{{ t('blocks.noChildren') }}</p>
    <ul v-else><li v-for="p in list.items" :key="p.id"><RouterLink :to="`/pages/${p.id}`" class="inline-block py-1"><bdi>{{ p.title }}</bdi></RouterLink></li></ul>
    <ListPager :list="list" />
  </nav>
</template>
