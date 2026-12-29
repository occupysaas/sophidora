<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { connectUrl, searchGidora, statusClass, useGidoraStatus, type GidoraIssue } from '../../gidora/gidora'
import AppButton from '../../ui/AppButton.vue'
import LoadingSpinner from '../../ui/LoadingSpinner.vue'

const props = defineProps<{
  jql: string
  limit?: number
  columns?: string
  macroDetails?: string
}>()

const { t } = useI18n()
const status = useGidoraStatus()
const state = ref<'loading' | 'unconnected' | 'invalid' | 'failed' | 'done'>('loading')
const issues = ref<GidoraIssue[]>([])
const hasMore = ref(false)
const invalidMessage = ref('')

const knownColumns = ['key', 'summary', 'status', 'type', 'assignee'] as const
type Column = (typeof knownColumns)[number]
const visibleColumns = computed<Column[]>(() => {
  if (!props.columns?.trim()) return [...knownColumns]
  const parsed = props.columns
    .split(',')
    .map((c) => c.trim().toLowerCase())
    .map((c) => (c === 'issuetype' ? 'type' : c))
    .filter((c): c is Column => (knownColumns as readonly string[]).includes(c))
  return parsed.length ? [...new Set(parsed)] : [...knownColumns]
})

const columnLabel: Record<Column, string> = {
  key: 'gidora.colKey',
  summary: 'gidora.colSummary',
  status: 'gidora.colStatus',
  type: 'gidora.colType',
  assignee: 'gidora.colAssignee',
}

async function load() {
  if (!status.value?.enabled) return
  if (!status.value.connected) {
    state.value = 'unconnected'
    return
  }
  state.value = 'loading'
  invalidMessage.value = ''
  const result = await searchGidora(props.jql, props.limit ?? 20)
  if (result.state === 'failed') {
    state.value = 'failed'
  } else if (result.state === 'invalid') {
    invalidMessage.value = result.message
    state.value = 'invalid'
  } else if (!result.connected) {
    state.value = 'unconnected'
  } else {
    issues.value = result.issues
    hasMore.value = result.hasMore
    state.value = 'done'
  }
}

watch(() => [status.value?.enabled, status.value?.connected, props.jql, props.limit], () => {
  void load()
}, { immediate: true })
</script>

<template>
  <details v-if="!status?.enabled" class="page-unknown">
    <summary>{{ t('page.unknown', { name: 'jira' }) }}</summary>
    <pre dir="ltr" tabindex="0">{{ macroDetails || jql }}</pre>
  </details>
  <section v-else class="page-gidora-block" :aria-label="t('gidora.issuesBlock')">
    <header class="mb-3 flex flex-wrap items-center justify-between gap-2">
      <div class="min-w-0">
        <p class="font-bold">{{ t('gidora.issuesBlock') }}</p>
        <p class="text-sm text-muted wrap-anywhere" dir="ltr"><code>{{ jql }}</code></p>
      </div>
      <AppButton v-if="status.connected && state !== 'loading'" @click="load">{{ t('gidora.refresh') }}</AppButton>
    </header>

    <LoadingSpinner v-if="state === 'loading'" />
    <div v-else-if="state === 'unconnected'" class="flex flex-wrap items-center gap-3">
      <p class="text-muted">{{ t('gidora.connectPrompt') }}</p>
      <a :href="connectUrl()" class="page-gidora-cta">{{ t('gidora.connect') }}</a>
    </div>
    <div v-else-if="state === 'invalid'" role="alert">
      <p class="font-bold text-accent">{{ invalidMessage || t('gidora.invalidJql') }}</p>
    </div>
    <div v-else-if="state === 'failed'" role="alert" class="flex flex-wrap items-center gap-3">
      <p class="font-bold text-accent">{{ t('gidora.failed') }}</p>
      <AppButton @click="load">{{ t('error.retry') }}</AppButton>
    </div>
    <p v-else-if="!issues.length" class="text-muted">{{ t('gidora.noIssues') }}</p>
    <template v-else>
      <div class="page-table" tabindex="0" role="group" :aria-label="t('gidora.issuesBlock')">
        <table>
          <thead>
            <tr>
              <th v-for="col in visibleColumns" :key="col" scope="col">{{ t(columnLabel[col]) }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="item in issues" :key="item.key">
              <td v-for="col in visibleColumns" :key="col">
                <a v-if="col === 'key'" :href="item.url" rel="noreferrer" dir="ltr" class="inline-block py-1 font-bold whitespace-nowrap">{{ item.key }}</a>
                <a v-else-if="col === 'summary'" :href="item.url" rel="noreferrer" class="inline-block py-1"><bdi>{{ item.summary }}</bdi></a>
                <span v-else-if="col === 'status'" :class="['page-status', 'inline-block', 'whitespace-nowrap', statusClass(item.statusCategory)]"><bdi>{{ item.status }}</bdi></span>
                <bdi v-else-if="col === 'type'">{{ item.issueType }}</bdi>
                <bdi v-else>{{ item.assignee || '—' }}</bdi>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <p v-if="hasMore" class="mt-2 text-sm text-muted">{{ t('gidora.moreResults', { count: issues.length }) }}</p>
    </template>
  </section>
</template>
