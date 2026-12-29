<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, type Schemas } from '../api/client'
import { focusError } from '../app/focus'
import { namesOf, people } from '../app/people'
import { labels } from '../labels/labels'
import AppButton from '../ui/AppButton.vue'
import CheckBox from '../ui/CheckBox.vue'
import { useCursorList } from '../ui/cursorList'
import EmptyState from '../ui/EmptyState.vue'
import FormActions from '../ui/FormActions.vue'
import FormField from '../ui/FormField.vue'
import FormRow from '../ui/FormRow.vue'
import ListPager from '../ui/ListPager.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import type { Choice, Search } from '../ui/search'
import SearchInput from '../ui/SearchInput.vue'
import TabList from '../ui/TabList.vue'
import TabPanel from '../ui/TabPanel.vue'
import { useTabs } from '../ui/tabs'
import TextArea from '../ui/TextArea.vue'
import TextInput from '../ui/TextInput.vue'

// What is looked for is in the address, so that going back from a page shows the
// same results, and a search can be sent to someone.
const { t, locale } = useI18n()
const route = useRoute()
const router = useRouter()
const names = ['query', 'label', 'space', 'author', 'from', 'to', 'archived', 'cql'] as const
type Asked = Record<(typeof names)[number], string>
const asked = computed(() => Object.fromEntries(names.map((name) => [name, String(route.query[name] ?? '')])) as Asked)
const form = reactive<Asked>({ query: '', label: '', space: '', author: '', from: '', to: '', archived: '', cql: '' })
// Someone fills in fields, or writes a query. A search uses one of them.
const { active } = useTabs(() => [{ key: 'fields', label: t('search.fields') }, { key: 'cql', label: t('search.cql') }], ref(route.query.cql ? 'cql' : 'fields'))
const wrong = ref('')
const withArchived = computed({ get: () => form.archived === 'true', set: (on) => (form.archived = on ? 'true' : '') })
const tried = ref(false)
const enough = ({ query, label, cql }: Asked) => !!(query.trim() || label || cql.trim())
const findLabels = labels()

const spaces: Search = async (query, signal) => {
  const { data } = await api.GET('/api/sophidora/1/spaces', { signal, params: { query: { query, limit: 21 } } })
  if (!data) throw new Error()
  return { options: data.results.slice(0, 20).map((s) => ({ value: s.id, label: s.name })), more: data.results.length > 20 }
}
/** The names of what the address has. */
const chosen = ref<{ space: Choice[]; author: Choice[] }>({ space: [], author: [] })
async function nameChosen({ space, author }: Asked) {
  const [found, person] = await Promise.all([
    space ? api.GET('/wiki/api/v2/spaces/{id}', { params: { path: { id: space } } }).catch(() => undefined) : undefined,
    author ? namesOf([author]) : undefined,
  ])
  chosen.value = { space: space ? [{ value: space, label: found?.data?.name ?? '?' }] : [], author: author ? [{ value: author, label: person?.get(author) ?? '?' }] : [] }
}

const authors = ref(new Map<string, string>())
const list = useCursorList<Schemas['SearchResult']>(async (cursor) => {
  const { query, label, space, author, from, to, archived, cql } = asked.value
  const { data, error } = await api.GET('/api/sophidora/1/search', { params: { query: cql ? { cql, archived: archived === 'true' || undefined, cursor } : { query: query.trim() ? query : undefined, label: label || undefined, spaceId: space || undefined, authorId: author || undefined, modifiedAfter: from || undefined, modifiedBefore: to || undefined, archived: archived === 'true' || undefined, cursor } } })
  wrong.value = error?.error.fields?.cql ?? ''
  if (data) authors.value = new Map([...authors.value, ...await namesOf(data.results.map((r) => r.authorId))])
  return data
})
watch(() => JSON.stringify(asked.value), () => {
  if (route.path !== '/search') return // the page is being left
  Object.assign(form, asked.value)
  if (enough(asked.value)) active.value = asked.value.cql ? 'cql' : 'fields'
  wrong.value = ''
  tried.value = false
  void nameChosen(asked.value)
  if (enough(asked.value)) void list.restart()
}, { immediate: true })

const ready = computed(() => (active.value === 'cql' ? !!form.cql.trim() : !!(form.query.trim() || form.label)))
function search() {
  tried.value = true
  if (!ready.value) return focusError('#search-form')
  const query = Object.fromEntries(names.flatMap((name) => (form[name] && (name === 'archived' || (name === 'cql') === (active.value === 'cql')) ? [[name, form[name]]] : [])))
  if (JSON.stringify(query) === JSON.stringify(route.query)) void list.restart()
  else void router.push({ query })
}
const date = (value: string) => new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium' }).format(new Date(value))
</script>

<template>
  <PageHeader :title="t('search.title')" />
  <form id="search-form" role="search" novalidate class="mb-4" @submit.prevent="search">
    <TabList :label="t('search.how')" class="mb-4" />
    <TabPanel tab="fields">
      <FormRow>
        <FormField :label="t('search.words')" :error="tried && active === 'fields' && !ready ? t('search.missing') : ''"><TextInput v-model="form.query" data-start type="search" maxlength="500" dir="auto" autocomplete="off" /></FormField>
        <FormField :label="t('search.label')"><SearchInput v-model="form.label" :options="asked.label ? [{ value: asked.label, label: asked.label }] : []" :search="findLabels" clearable /></FormField>
        <FormField :label="t('space.title')"><SearchInput v-model="form.space" :options="chosen.space" :search="spaces" clearable /></FormField>
        <FormField :label="t('search.author')"><SearchInput v-model="form.author" :options="chosen.author" :search="people" people clearable /></FormField>
        <FormField :label="t('search.from')"><TextInput v-model="form.from" type="date" /></FormField>
        <FormField :label="t('search.to')"><TextInput v-model="form.to" type="date" /></FormField>
      </FormRow>
    </TabPanel>
    <TabPanel tab="cql">
      <FormField :label="t('search.cql')" :error="tried && active === 'cql' && !ready ? t('search.cqlMissing') : wrong"><TextArea v-model="form.cql" maxlength="10000" dir="ltr" spellcheck="false" class="font-mono" /></FormField>
      <p class="mt-1 mb-4 text-sm text-muted">{{ t('search.cqlHint') }} <bdi dir="ltr"><code class="wrap-anywhere">type = page and label = "how-to" and lastmodified > now("-4w") order by title</code></bdi></p>
    </TabPanel>
    <FormRow>
      <CheckBox v-model="withArchived" class="sm:col-span-2" :label="t('removed.searchToo')" />
      <FormActions><AppButton type="submit" variant="primary">{{ t('search.search') }}</AppButton></FormActions>
    </FormRow>
  </form>
  <template v-if="enough(asked)">
    <LoadingSpinner v-if="list.state === 'loading'" />
    <EmptyState v-else-if="list.state === 'failed' && !wrong" :title="t('error.title')" :text="t('error.text')"><AppButton @click="list.reload">{{ t('error.retry') }}</AppButton></EmptyState>
    <EmptyState v-else-if="!wrong && !list.items.length" :title="t('search.none')" :text="t('search.noneText')" />
    <ul v-else-if="!wrong" role="list" :aria-label="t('search.results')" class="divide-y divide-hair border-y border-hair">
      <li v-for="r in list.items" :key="r.type + r.id" class="py-3">
        <RouterLink v-if="r.type === 'page'" :to="`/pages/${r.id}`" class="inline-block max-w-full py-1 text-lg font-bold wrap-anywhere hover:underline"><bdi>{{ r.title }}</bdi></RouterLink>
        <a v-else :href="`/api/sophidora/1/attachments/${r.id}/download`" class="inline-block max-w-full py-1 text-lg font-bold wrap-anywhere hover:underline"><bdi>{{ r.title }}</bdi></a>
        <p v-if="r.type === 'attachment'" class="wrap-anywhere"><i18n-t keypath="search.fileOn" scope="global"><template #page><RouterLink :to="`/pages/${r.pageId}`" class="inline-block py-1 text-accent underline"><bdi>{{ r.pageTitle }}</bdi></RouterLink></template></i18n-t></p>
        <p v-if="r.excerpt.length" dir="auto" class="max-w-prose wrap-anywhere"><template v-for="(part, i) in r.excerpt" :key="i"><mark v-if="part.match" class="bg-selected font-bold text-selected-ink">{{ part.text }}</mark><template v-else>{{ part.text }}</template></template></p>
        <p class="text-sm wrap-anywhere text-muted"><bdi>{{ r.spaceName }}</bdi> · <template v-if="r.archived">{{ t('removed.archived') }} · </template> <i18n-t keypath="page.changed" scope="global"><template #name><bdi>{{ authors.get(r.authorId) ?? '?' }}</bdi></template><template #date><bdi>{{ date(r.modifiedAt) }}</bdi></template></i18n-t></p>
      </li>
    </ul>
    <ListPager v-if="!wrong" :list="list" />
  </template>
</template>
