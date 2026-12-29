<script setup lang="ts">
import { computed, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api/client'
import AppButton from '../ui/AppButton.vue'
import { useCursorList } from '../ui/cursorList'
import ListPager from '../ui/ListPager.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import { isPicture, sizeText, type FileOnPage } from './files'

// The files of a page as a block in its text, or only its pictures.
const props = defineProps<{ page: string; gallery?: boolean }>()
const { t, locale } = useI18n()
const root = useTemplateRef<HTMLElement>('root')
const list = useCursorList<FileOnPage>(async (cursor) => (await api.GET('/wiki/api/v2/pages/{id}/attachments', { params: { path: { id: props.page }, query: { limit: 50, cursor } } })).data, () => root.value)
void list.restart()
const shown = computed(() => (props.gallery ? list.items.filter((f) => isPicture(f.mediaType)) : list.items))
</script>

<template>
  <div ref="root" tabindex="-1" role="group" :aria-label="t(gallery ? 'blocks.gallery' : 'files.title')">
    <LoadingSpinner v-if="list.state === 'loading'" />
    <p v-else-if="list.state === 'failed'">{{ t('error.title') }} <AppButton @click="list.reload">{{ t('error.retry') }}</AppButton></p>
    <p v-else-if="!shown.length" class="text-muted">{{ t(gallery ? 'blocks.noPictures' : 'files.none') }}</p>
    <div v-else-if="gallery" class="page-gallery">
      <a v-for="f in shown" :key="f.id" :href="f.downloadLink"><img :src="`${f.downloadLink}&size=small`" :alt="f.title" loading="lazy" /></a>
    </div>
    <ul v-else>
      <li v-for="f in shown" :key="f.id"><a :href="f.downloadLink" class="inline-block py-1"><bdi>{{ f.title }}</bdi></a> <span class="text-muted"><bdi>{{ sizeText(f.fileSize, locale) }}</bdi></span></li>
    </ul>
    <ListPager :list="list" />
  </div>
</template>
