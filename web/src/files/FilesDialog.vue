<script setup lang="ts">
import { computed, ref, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { namesOf } from '../app/people'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import ChoiceMenu from '../ui/ChoiceMenu.vue'
import { useCursorList } from '../ui/cursorList'
import EmptyState from '../ui/EmptyState.vue'
import ListPager from '../ui/ListPager.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import { fresh, isPicture, sizeText, upload, type FileOnPage } from './files'

// The files on a page: adding, replacing, their versions, and deleting.
const props = defineProps<{ page: Schemas['Page']; canEdit: boolean }>()
const open = defineModel<boolean>('open', { required: true })
const { t, locale } = useI18n()
const session = useSessionStore()
const heading = useTemplateRef<HTMLElement>('heading')
const versionsHeading = useTemplateRef<HTMLElement>('versionsHeading')
const names = ref(new Map<string, string>())

async function withNames(part: Schemas['Attachments'] | undefined) {
  if (part) names.value = new Map([...names.value, ...await namesOf(part.results.map((f) => f.version.authorId))])
  return part
}
const list = useCursorList<FileOnPage>(async (cursor) =>
  withNames((await api.GET('/wiki/api/v2/pages/{id}/attachments', { params: { path: { id: props.page.id }, query: { cursor, limit: 50, sort: '-modified-date' } } })).data), () => heading.value)
let changed = false
watch(open, (shown) => {
  if (shown) {
    problems.value = []
    changed = false
    void list.restart()
  } else if (changed) fresh.value++
}, { immediate: true })

const chooser = useTemplateRef<HTMLInputElement>('chooser')
/** The file that the chosen one replaces. */
const replaced = ref<FileOnPage>()
function choose(file?: FileOnPage) {
  replaced.value = file
  chooser.value!.multiple = !file
  chooser.value!.click()
}
const adding = ref<string>()
const problems = ref<string[]>([])
async function add(files: File[], name = (file: File) => file.name) {
  if (adding.value !== undefined || !files.length) return
  problems.value = []
  for (const file of files) {
    if (file.size > session.fileLimit) {
      problems.value.push(t('files.tooLarge', { name: file.name, size: sizeText(session.fileLimit, locale.value) }))
      continue
    }
    adding.value = file.name
    if (await upload(props.page.id, file, name(file))) changed = true
    else problems.value.push(t('files.failed', { name: file.name }))
  }
  adding.value = undefined
  await list.restart()
}
function chosen() {
  const files = [...chooser.value!.files ?? []]
  chooser.value!.value = '' // or choosing the same one again would do nothing
  const title = replaced.value?.title
  void add(files, title === undefined ? undefined : () => title)
}
const mayAdd = computed(() => props.canEdit && session.fileLimit > 0)
function dropped(event: DragEvent) {
  if (mayAdd.value) void add([...event.dataTransfer?.files ?? []])
}

const about = ref<FileOnPage>()
const versionsOpen = ref(false)
const versions = useCursorList<FileOnPage>(async (cursor) =>
  withNames((await api.GET('/api/sophidora/1/attachments/{id}/versions', { params: { path: { id: about.value!.id }, query: { cursor, limit: 50 } } })).data), () => versionsHeading.value)

const deleting = ref(false)
const busy = ref(false)
const failed = ref(false)
async function remove() {
  if (busy.value) return
  busy.value = true
  const { response } = await api.DELETE('/wiki/api/v2/attachments/{id}', { params: { path: { id: about.value!.id } } }).catch(() => ({ response: undefined }))
  busy.value = false
  failed.value = !response?.ok
  if (failed.value) return
  deleting.value = false
  changed = true
  await list.restart()
  heading.value?.focus() // the button that opened the question is gone
}

const actions = computed(() => [
  { value: 'versions' as const, label: t('history.versions') },
  ...(mayAdd.value ? [{ value: 'replace' as const, label: t('files.replace') }] : []),
  ...(props.canEdit ? [{ value: 'delete' as const, label: t('files.delete') }] : []),
])
function act(action: 'versions' | 'replace' | 'delete', file: FileOnPage) {
  if (action === 'replace') return choose(file)
  about.value = file
  if (action === 'versions') {
    versionsOpen.value = true
    void versions.restart()
  } else {
    failed.value = false
    deleting.value = true
  }
}
const date = (value: string) => new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(value))
</script>

<template>
  <AppDialog v-model:open="open" large :title="t('files.title')">
    <div class="min-h-full" @dragover.prevent @drop.prevent="dropped">
      <div v-if="canEdit" class="mb-4">
        <p v-if="!mayAdd" class="text-muted">{{ t('files.off') }}</p>
        <template v-else>
          <AppButton variant="primary" :aria-busy="adding !== undefined" @click="adding === undefined && choose()">{{ t('files.add') }}</AppButton>
          <p class="mt-2 text-sm text-muted">{{ t('files.hint', { size: sizeText(session.fileLimit, locale) }) }}</p>
          <input ref="chooser" type="file" class="hidden" :aria-label="t('files.add')" @change="chosen" />
        </template>
        <p role="status" class="wrap-anywhere">{{ adding === undefined ? '' : t('files.adding', { name: adding }) }}</p>
        <div role="alert"><p v-for="problem in problems" :key="problem" class="font-bold wrap-anywhere text-accent">{{ problem }}</p></div>
      </div>
      <h3 ref="heading" tabindex="-1" class="sr-only">{{ t('files.title') }}</h3>
      <LoadingSpinner v-if="list.state === 'loading'" />
      <EmptyState v-else-if="list.state === 'failed'" :title="t('error.title')" :text="t('error.text')"><AppButton @click="list.reload">{{ t('error.retry') }}</AppButton></EmptyState>
      <EmptyState v-else-if="!list.items.length" :title="t('files.none')" />
      <ul v-else role="list" class="border-t border-hair">
        <li v-for="f in list.items" :key="f.id" class="flex items-center gap-4 border-b border-hair py-2">
          <span class="flex size-12 shrink-0 items-center justify-center overflow-hidden rounded bg-tag" aria-hidden="true">
            <img v-if="isPicture(f.mediaType)" :src="`${f.downloadLink}&size=small`" alt="" loading="lazy" class="size-full object-contain" />
            <span v-else dir="ltr" class="truncate px-1 text-xs font-bold">{{ /\.(\w{1,5})$/.exec(f.title)?.[1]?.toUpperCase() }}</span>
          </span>
          <div class="min-w-0 grow">
            <a :href="f.downloadLink" class="inline-block py-1 font-bold wrap-anywhere text-accent underline"><bdi>{{ f.title }}</bdi></a>
            <p class="text-sm wrap-anywhere text-muted"><bdi>{{ sizeText(f.fileSize, locale) }}</bdi> · <bdi>{{ names.get(f.version.authorId) ?? '?' }}</bdi>, <bdi>{{ date(f.version.createdAt) }}</bdi><template v-if="f.version.number > 1"> · {{ t('history.version', { number: f.version.number }) }}</template></p>
          </div>
          <ChoiceMenu icon="more" :label="t('files.actions', { name: f.title })" :options="actions" @choose="act($event, f)" />
        </li>
      </ul>
      <ListPager :list="list" />
    </div>
    <AppDialog v-model:open="versionsOpen" wide :title="t('history.versions')">
      <h3 ref="versionsHeading" tabindex="-1" class="mb-2 font-bold wrap-anywhere outline-none"><bdi>{{ about?.title }}</bdi></h3>
      <LoadingSpinner v-if="versions.state === 'loading'" />
      <EmptyState v-else-if="versions.state === 'failed'" :title="t('error.title')" :text="t('error.text')"><AppButton @click="versions.reload">{{ t('error.retry') }}</AppButton></EmptyState>
      <ul v-else role="list" class="border-t border-hair">
        <li v-for="v in versions.items" :key="v.version.number" class="border-b border-hair py-2">
          <a :href="v.downloadLink" class="inline-block py-1 font-bold text-accent underline">{{ t('history.version', { number: v.version.number }) }}</a>
          <p class="text-sm wrap-anywhere text-muted"><bdi>{{ sizeText(v.fileSize, locale) }}</bdi> · <bdi>{{ names.get(v.version.authorId) ?? '?' }}</bdi>, <bdi>{{ date(v.version.createdAt) }}</bdi></p>
          <p v-if="v.comment" class="text-sm wrap-anywhere" dir="auto">{{ v.comment }}</p>
        </li>
      </ul>
      <ListPager :list="versions" />
    </AppDialog>
    <AppDialog v-model:open="deleting" :title="t('files.deleteQuestion')">
      <p class="mb-2 font-bold wrap-anywhere"><bdi>{{ about?.title }}</bdi></p>
      <p>{{ t('files.deleteText') }}</p>
      <div role="alert"><p v-if="failed" class="mt-2 font-bold text-accent">{{ t('error.connection') }}</p></div>
      <template #footer="{ close }">
        <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
        <AppButton variant="danger" :aria-busy="busy" @click="remove">{{ t(busy ? 'state.loading' : 'files.delete') }}</AppButton>
      </template>
    </AppDialog>
  </AppDialog>
</template>
