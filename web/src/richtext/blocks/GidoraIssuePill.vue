<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { connectUrl, fetchGidoraIssue, statusClass, useGidoraStatus, type GidoraIssue } from '../../gidora/gidora'

const props = defineProps<{
  issueKey: string
  href?: string
  fallbackLabel?: string
  macroFallback?: { name: string; details: string }
}>()

const { t } = useI18n()
const status = useGidoraStatus()
const state = ref<'loading' | 'unconnected' | 'found' | 'missing' | 'failed'>('loading')
const issue = ref<GidoraIssue>()

const issueHref = computed(() => {
  if (props.href) return props.href
  const base = status.value?.url?.replace(/\/+$/, '')
  return base ? `${base}/browse/${encodeURIComponent(props.issueKey)}` : ''
})

async function load() {
  if (!status.value?.enabled) return
  if (!status.value.connected) {
    state.value = 'unconnected'
    return
  }
  state.value = 'loading'
  const result = await fetchGidoraIssue(props.issueKey)
  if (result.failed) {
    state.value = 'failed'
  } else if (!result.connected) {
    state.value = 'unconnected'
  } else if (result.issue) {
    issue.value = result.issue
    state.value = 'found'
  } else {
    state.value = 'missing'
  }
}

watch(() => [status.value?.enabled, status.value?.connected, props.issueKey], () => {
  void load()
}, { immediate: true })
</script>

<template>
  <template v-if="!status?.enabled">
    <details v-if="macroFallback" class="page-unknown">
      <summary>{{ t('page.unknown', { name: macroFallback.name }) }}</summary>
      <pre dir="ltr" tabindex="0">{{ macroFallback.details }}</pre>
    </details>
    <a v-else-if="href" :href="href" rel="noreferrer">{{ fallbackLabel || href }}</a>
    <span v-else class="page-unknown" dir="ltr">{{ issueKey }}</span>
  </template>
  <span v-else class="page-gidora-pill">
    <template v-if="state === 'found' && issue">
      <a :href="issue.url" rel="noreferrer" class="page-gidora-link">
        <span dir="ltr" class="font-bold whitespace-nowrap">{{ issue.key }}</span>
        <bdi>{{ issue.summary }}</bdi>
      </a>
      <span v-if="issue.status" :class="['page-status', 'whitespace-nowrap', statusClass(issue.statusCategory)]"><bdi>{{ issue.status }}</bdi></span>
    </template>
    <template v-else-if="state === 'unconnected'">
      <a v-if="issueHref" :href="issueHref" rel="noreferrer" dir="ltr" class="page-gidora-link font-bold">{{ issueKey }}</a>
      <span v-else dir="ltr" class="font-bold">{{ issueKey }}</span>
      <a :href="connectUrl()" class="page-gidora-connect">{{ t('gidora.connect') }}</a>
    </template>
    <template v-else-if="state === 'missing'">
      <a v-if="issueHref" :href="issueHref" rel="noreferrer" dir="ltr" class="page-gidora-link font-bold">{{ issueKey }}</a>
      <span v-else dir="ltr" class="font-bold">{{ issueKey }}</span>
      <span class="text-sm text-muted">{{ t('gidora.unavailable') }}</span>
    </template>
    <template v-else-if="state === 'failed'">
      <a v-if="issueHref" :href="issueHref" rel="noreferrer" dir="ltr" class="page-gidora-link font-bold">{{ issueKey }}</a>
      <span v-else dir="ltr" class="font-bold">{{ issueKey }}</span>
      <span class="text-sm text-muted">{{ t('gidora.failed') }}</span>
    </template>
    <template v-else>
      <a v-if="issueHref" :href="issueHref" rel="noreferrer" dir="ltr" class="page-gidora-link font-bold">{{ issueKey }}</a>
      <span v-else dir="ltr" class="font-bold">{{ issueKey }}</span>
      <span class="text-sm text-muted">{{ t('gidora.loading') }}</span>
    </template>
  </span>
</template>
