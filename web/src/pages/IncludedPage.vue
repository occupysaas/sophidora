<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { excerptOf } from '../richtext/blocks/macros'
import AppButton from '../ui/AppButton.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import DocumentView from './DocumentView'

// Another page in the text of one, or only its excerpt. Pages that it includes
// itself are links, so a page can't include itself forever.
const props = defineProps<{ page: string; title: string; excerpt?: string }>()
const { t } = useI18n()
const state = ref<'loading' | 'failed' | 'missing' | 'done'>('loading')
const found = ref<Schemas['PageDocument']>()
async function load() {
  state.value = 'loading'
  const { data, response } = await api.GET('/api/sophidora/1/pages/{id}/document', { params: { path: { id: props.page } } }).catch(() => ({ data: undefined, response: undefined }))
  found.value = data
  state.value = data ? 'done' : response?.status === 404 ? 'missing' : 'failed'
}
void load()
const shown = computed(() => {
  const document = found.value?.document
  if (!document || props.excerpt === undefined) return document
  const content = excerptOf(document, props.excerpt)
  return content && { ...document, content }
})
</script>

<template>
  <div role="group" :aria-label="t('blocks.include', { page: title })">
    <LoadingSpinner v-if="state === 'loading'" />
    <p v-else-if="state === 'failed'">{{ t('error.title') }} <AppButton @click="load">{{ t('error.retry') }}</AppButton></p>
    <p v-else-if="state === 'missing'" class="page-unknown">{{ t('links.missing') }}</p>
    <DocumentView v-else-if="shown?.content.length" :document="shown" :page="page" />
    <p v-else class="page-unknown">{{ t('blocks.include', { page: title }) }}</p>
  </div>
</template>
