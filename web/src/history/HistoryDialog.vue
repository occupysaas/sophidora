<script setup lang="ts">
import { computed, ref, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { namesOf } from '../app/people'
import DocumentView from '../pages/DocumentView'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import { useCursorList } from '../ui/cursorList'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import ListPager from '../ui/ListPager.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import SearchInput from '../ui/SearchInput.vue'
import TabList from '../ui/TabList.vue'
import TabPanel from '../ui/TabPanel.vue'
import { useTabs } from '../ui/tabs'
import ChangeList from './ChangeList.vue'

// The versions of a page: what changed in one, how the page looked, and
// bringing it back. The list has no texts. They load when a version is chosen.
const props = defineProps<{ page: Schemas['Page']; canEdit: boolean }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ restored: [] }>()
const { t, locale } = useI18n()
const heading = useTemplateRef<HTMLElement>('heading')
const names = ref(new Map<string, string>())
const chosen = ref<number>()
/** The version that the chosen one is compared with. 0 is an empty page. */
const other = ref('0')
/** The version before the chosen one, once it is known. An imported page can lack some numbers. */
const before = ref<number>()
const shown = ref<{ chosen: Schemas['PageDocument']; other: Schemas['PageDocument'] }>()
const state = ref<'loading' | 'failed' | 'done'>('loading')
const busy = ref(false)
const failed = ref(false)
const view = ref('changes')
useTabs(() => [{ key: 'changes', label: t('history.changes') }, { key: 'page', label: t('page.page') }], view)

const list = useCursorList<Schemas['PageVersion']>(async (cursor) => {
  const { data } = await api.GET('/wiki/api/v2/pages/{id}/versions', { params: { path: { id: props.page.id }, query: { cursor } } })
  if (data) names.value = await namesOf(data.results.map((v) => v.authorId))
  return data
}, () => heading.value)
const date = (v: Schemas['Version']) => new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(v.createdAt))

let latest = 0
async function get(number: number): Promise<Schemas['PageDocument']> {
  // Before its first version, a page had nothing.
  if (number === 0) return { id: props.page.id, spaceId: props.page.spaceId, title: '', canEdit: false, canCreate: false, canDelete: false, canBringBack: false, canComment: false, labels: [], comments: [], restriction: 'none', version: { number: 0, createdAt: '', authorId: '', message: '', minorEdit: false }, document: { type: 'doc', content: [] } }
  const { data } = await api.GET('/api/sophidora/1/pages/{id}/versions/{number}/document', { params: { path: { id: props.page.id, number } } })
  if (!data) throw new Error()
  return data
}
async function load() {
  if (chosen.value === undefined) return
  const mine = ++latest
  state.value = 'loading'
  failed.value = false
  try {
    const [a, b] = await Promise.all([get(chosen.value), get(Number(other.value))])
    if (mine !== latest) return
    shown.value = { chosen: a, other: b }
    state.value = 'done'
  } catch {
    if (mine === latest) state.value = 'failed'
  }
}
async function choose(number: number) {
  const mine = ++latest
  chosen.value = number
  state.value = 'loading'
  // The list goes from new to old. Only below its last line does the server have to say what comes.
  const next = list.items[list.items.findIndex((v) => v.number === number) + 1]
  before.value = next?.number
  other.value = String(next?.number ?? 0)
  if (!next && list.hasNext) {
    const { data } = await api.GET('/wiki/api/v2/pages/{id}/versions/{number}', { params: { path: { id: props.page.id, number } } }).catch(() => ({ data: undefined }))
    if (mine !== latest) return
    if (!data) {
      state.value = 'failed'
      return
    }
    before.value = data.prevVersion
    other.value = String(data.prevVersion ?? 0)
  }
  before.value ??= 0
  void load()
}
const retry = () => (before.value === undefined ? choose(chosen.value!) : load())
// Older first, whichever way round they were chosen.
const pair = computed(() => {
  if (!shown.value) return
  const { chosen: a, other: b } = shown.value
  return a.version.number < b.version.number ? { before: a, after: b } : { before: b, after: a }
})
/** Those in the list, the one before and the newest. Any other can be typed. */
const others = async (text: string) => {
  const newest = props.page.version.number
  const typed = Number(text.replace(/\D/g, ''))
  const numbers = typed ? [typed] : [newest, ...list.items.map((v) => v.number), before.value ?? 0]
  return { options: [...new Set(numbers)].filter((n) => n > 0 && n <= newest && n !== chosen.value).map(option) }
}
const option = (n: number) => ({ value: String(n), label: n === 0 ? t('history.empty') : t('history.version', { number: n }) })
const current = computed(() => [option(Number(other.value))])

watch(open, async (isOpen) => {
  latest++
  if (!isOpen) return
  shown.value = chosen.value = undefined
  view.value = 'changes'
  await list.restart()
  if (list.items[0]) void choose(list.items[0].number)
}, { immediate: true })

async function restore() {
  if (busy.value || chosen.value === undefined) return
  busy.value = true
  failed.value = false
  const { data } = await api.POST('/api/sophidora/1/pages/{id}/versions/{number}/restore', { params: { path: { id: props.page.id, number: chosen.value } } }).catch(() => ({ data: undefined }))
  busy.value = false
  failed.value = !data
  if (!data) return
  open.value = false
  emit('restored')
}
</script>

<template>
  <AppDialog v-model:open="open" large :title="t('history.title')">
    <div class="grid gap-6 md:grid-cols-[17rem_1fr]">
      <section class="min-w-0">
        <h3 ref="heading" tabindex="-1" class="mb-2 font-bold outline-none">{{ t('history.versions') }}</h3>
        <LoadingSpinner v-if="list.state === 'loading'" />
        <EmptyState v-else-if="list.state === 'failed'" :title="t('error.title')" :text="t('error.text')"><AppButton @click="list.reload">{{ t('error.retry') }}</AppButton></EmptyState>
        <ol v-else role="list" class="max-md:max-h-60 max-md:overflow-y-auto">
          <li v-for="v in list.items" :key="v.number" class="border-b border-hair">
            <button type="button" :aria-pressed="chosen === v.number" class="w-full cursor-pointer border-s-4 border-transparent px-3 py-2 text-start hover:bg-tag focus-visible:-outline-offset-3 aria-pressed:border-selected-rule aria-pressed:bg-selected aria-pressed:text-selected-ink" @click="choose(v.number)">
              <span class="block font-bold">{{ t('history.version', { number: v.number }) }}<template v-if="v.number === page.version.number"> · {{ t('history.newest') }}</template></span>
              <span class="block text-sm wrap-anywhere"><bdi>{{ names.get(v.authorId) ?? '?' }}</bdi>, <bdi>{{ date(v) }}</bdi></span>
              <span v-if="v.message" class="block text-sm wrap-anywhere" dir="auto">{{ v.message }}</span>
            </button>
          </li>
        </ol>
        <ListPager :list="list" />
      </section>
      <section v-if="chosen !== undefined" class="min-w-0">
        <div class="mb-4 flex flex-wrap items-center gap-4">
          <h3 class="min-w-0 grow font-bold">{{ t('history.version', { number: chosen }) }}</h3>
          <AppButton v-if="canEdit && chosen !== page.version.number" :aria-busy="busy" @click="restore">{{ t(busy ? 'state.loading' : 'history.restore') }}</AppButton>
        </div>
        <div role="alert"><p v-if="failed" class="mb-4 font-bold text-accent">{{ t('error.connection') }}</p></div>
        <TabList :label="t('history.show')" />
        <TabPanel tab="changes" class="pt-4">
          <FormField v-if="page.version.number > 1" :label="t('history.with')"><SearchInput v-model="other" :options="current" :search="others" @choose="load" /></FormField>
          <LoadingSpinner v-if="state === 'loading'" />
          <EmptyState v-else-if="state === 'failed'" :title="t('error.title')" :text="t('error.text')"><AppButton @click="retry">{{ t('error.retry') }}</AppButton></EmptyState>
          <ChangeList v-else-if="pair" v-bind="pair" />
        </TabPanel>
        <TabPanel tab="page" class="pt-4">
          <LoadingSpinner v-if="state === 'loading'" />
          <EmptyState v-else-if="state === 'failed'" :title="t('error.title')" :text="t('error.text')"><AppButton @click="retry">{{ t('error.retry') }}</AppButton></EmptyState>
          <template v-else-if="shown">
            <p class="mb-4 text-2xl font-bold wrap-anywhere" dir="auto">{{ shown.chosen.title }}</p>
            <DocumentView v-if="shown.chosen.document.content.length" :document="shown.chosen.document" :page="page.id" />
            <p v-else class="text-muted">{{ t('page.empty') }}</p>
          </template>
        </TabPanel>
      </section>
    </div>
  </AppDialog>
</template>
