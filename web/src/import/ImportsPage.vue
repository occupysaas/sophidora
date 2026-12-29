<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { useUnsaved } from '../app/unsaved'
import { sizeText } from '../files/files'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import EmptyState from '../ui/EmptyState.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import StartDialog from './StartDialog.vue'
import { uploadExport } from './uploadExport'

// Exports on the server, and checking and importing them. For administrators.
// The server refuses everyone else too.
const { t, locale } = useI18n()
const session = useSessionStore()
const imports = ref<Schemas['Imports']>()
const state = ref<'loading' | 'failed' | 'done'>('loading')
const problem = ref('')
const run = computed(() => imports.value?.run)
const active = computed(() => run.value?.state === 'waiting' || run.value?.state === 'running')

let timer: number | undefined
let gone = false
async function load() {
  clearTimeout(timer)
  const { data } = await api.GET('/api/sophidora/1/imports').catch(() => ({ data: undefined }))
  if (gone) return
  if (data) imports.value = data
  state.value = imports.value ? 'done' : 'failed'
  // It goes on when the connection works again.
  if (active.value) timer = window.setTimeout(load, 2000)
}
if (session.user?.administrator) void load()
onBeforeUnmount(() => {
  gone = true
  clearTimeout(timer)
  sending?.abort()
})

const date = (value: string) => new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(value))
const states = { waiting: 'imports.waiting', running: 'imports.running', done: 'imports.done', failed: 'imports.failed', stopped: 'imports.stopped' }

const chooser = ref<HTMLInputElement>()
const uploading = ref<{ name: string; part: number }>()
let sending: AbortController | undefined
useUnsaved(() => !!uploading.value)
async function chosen() {
  const file = chooser.value?.files?.[0]
  if (chooser.value) chooser.value.value = ''
  if (!file || uploading.value) return
  const limit = imports.value!.uploadLimit
  problem.value = ''
  if (!/.\.zip$/i.test(file.name)) problem.value = t('imports.notZip')
  else if (file.size > limit) problem.value = t('imports.tooLarge', { size: sizeText(limit, locale.value) })
  if (problem.value) return
  uploading.value = { name: file.name, part: 0 }
  sending = new AbortController()
  const { signal } = sending
  const status = await uploadExport(file, (part) => uploading.value && (uploading.value.part = part), signal)
  uploading.value = undefined
  if (gone) return
  if (status !== 201 && !signal.aborted) problem.value = status === 413 ? t('imports.tooLarge', { size: sizeText(limit, locale.value) }) : t('error.connection')
  await load()
}

const busy = ref(false)
async function send(request: Promise<{ response: Response }>) {
  if (busy.value) return
  busy.value = true
  const { response } = await request.catch(() => ({ response: undefined }))
  busy.value = false
  problem.value = response?.ok ? '' : t(response?.status === 409 ? 'imports.busy' : response?.status === 404 ? 'imports.gone' : 'error.connection')
  await load()
}
const check = (file: string) => send(api.POST('/api/sophidora/1/imports', { body: { file, importing: false } }))
const stop = () => send(api.POST('/api/sophidora/1/imports/stop'))

const file = ref('')
const starting = ref(false)
const deleting = ref(false)
function ask(name: string, what: 'start' | 'delete') {
  file.value = name
  if (what === 'start') starting.value = true
  else deleting.value = true
}
async function remove() {
  await send(api.DELETE('/api/sophidora/1/imports/files/{name}', { params: { path: { name: file.value } } }))
  deleting.value = false
}
</script>

<template>
  <PageHeader :title="t('imports.title')"><AppButton v-if="imports?.enabled && imports.uploadLimit" :disabled="!!uploading" @click="chooser?.click()">{{ t('imports.upload') }}</AppButton></PageHeader>
  <input ref="chooser" type="file" accept=".zip,application/zip" class="hidden" :aria-label="t('imports.upload')" @change="chosen" />
  <EmptyState v-if="!session.user?.administrator" :title="t('imports.refused')" />
  <LoadingSpinner v-else-if="state === 'loading'" />
  <EmptyState v-else-if="state === 'failed'" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
  <EmptyState v-else-if="!imports!.enabled" :title="t('imports.off')" :text="t('imports.offText', { setting: 'SOPHIDORA_IMPORT_DIR' })" />
  <template v-else>
    <p class="mb-6 max-w-prose text-muted">{{ t('imports.text') }}</p>
    <div role="alert"><p v-if="problem" class="mb-4 font-bold text-accent wrap-anywhere">{{ problem }}</p></div>
    <div v-if="uploading" class="mb-6 grid max-w-prose gap-2">
      <label for="uploading" class="wrap-anywhere">{{ t('files.adding', { name: uploading.name }) }}</label>
      <progress id="uploading" class="h-3 w-full accent-accent" :value="uploading.part" max="1" />
      <div><AppButton @click="sending?.abort()">{{ t('action.cancel') }}</AppButton></div>
    </div>

    <h2 class="mb-2 text-lg font-bold">{{ t('imports.files') }}</h2>
    <EmptyState v-if="!imports!.files.length" :title="t('imports.empty')" />
    <ul v-else role="list" class="divide-y divide-hair border-y border-hair">
      <li v-for="f in imports!.files" :key="f.name" class="flex flex-wrap items-center gap-x-6 gap-y-2 py-3">
        <div class="min-w-0 grow basis-60">
          <p class="font-bold wrap-anywhere"><bdi>{{ f.name }}</bdi></p>
          <p class="text-sm text-muted">{{ sizeText(f.size, locale) }} · {{ date(f.modifiedAt) }}</p>
        </div>
        <div class="flex flex-wrap gap-2">
          <AppButton :disabled="active" @click="check(f.name)">{{ t('imports.check') }}<span class="sr-only">: {{ f.name }}</span></AppButton>
          <AppButton :disabled="active" @click="ask(f.name, 'start')">{{ t('imports.import') }}<span class="sr-only">: {{ f.name }}</span></AppButton>
          <AppButton :disabled="active && run?.file === f.name" @click="ask(f.name, 'delete')">{{ t('files.delete') }}<span class="sr-only">: {{ f.name }}</span></AppButton>
        </div>
      </li>
    </ul>

    <section v-if="run" class="mt-8">
      <h2 class="mb-2 text-lg font-bold">{{ t(run.importing ? 'imports.lastImport' : 'imports.lastCheck') }}</h2>
      <p class="font-bold wrap-anywhere"><bdi>{{ run.file }}</bdi></p>
      <p class="mb-2 text-sm text-muted">{{ date(run.createdAt) }}</p>
      <p role="status" class="mb-2 w-fit rounded bg-tag px-3 py-1 font-bold">{{ t(run.stopping && active ? 'imports.stopping' : states[run.state]) }}</p>
      <div v-if="active" class="mb-4 grid max-w-prose gap-2">
        <label for="importing">{{ run.pages ? t('imports.progress', { done: run.pagesDone, all: run.pages }) : t('imports.reading') }}</label>
        <progress id="importing" class="h-3 w-full accent-accent" v-bind="run.pages ? { value: run.pagesDone, max: run.pages } : {}" />
        <div><AppButton :disabled="run.stopping" :aria-busy="busy" @click="stop">{{ t('imports.stop') }}</AppButton></div>
      </div>
      <p v-if="run.importing && run.state === 'done'" class="mb-4 max-w-prose"><i18n-t keypath="imports.next" scope="global"><template #page><RouterLink to="/imported-people" class="font-bold underline">{{ t('nav.importedPeople') }}</RouterLink></template></i18n-t></p>
      <pre v-if="run.report" tabindex="0" role="region" :aria-label="t('imports.report')" lang="en" dir="ltr" class="max-h-[32rem] overflow-auto rounded border border-hair p-4 text-sm">{{ run.report.trim() }}</pre>
    </section>

    <StartDialog v-model:open="starting" :file="file" @started="load" />
    <AppDialog v-model:open="deleting" :title="t('imports.deleteQuestion')">
      <p class="mb-2 font-bold wrap-anywhere"><bdi>{{ file }}</bdi></p>
      <p>{{ t('imports.deleteText') }}</p>
      <template #footer="{ close }">
        <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
        <AppButton variant="danger" :aria-busy="busy" @click="remove">{{ t(busy ? 'state.loading' : 'files.delete') }}</AppButton>
      </template>
    </AppDialog>
  </template>
</template>
