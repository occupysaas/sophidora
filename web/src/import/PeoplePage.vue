<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import { useCursorList } from '../ui/cursorList'
import EmptyState from '../ui/EmptyState.vue'
import ListPager from '../ui/ListPager.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import MatchDialog from './MatchDialog.vue'

// People from imports who have no account here yet. For administrators. The
// server refuses everyone else too.
type Imported = Schemas['ImportedPerson']
const { t } = useI18n()
const session = useSessionStore()
const person = ref<Imported>()
const matching = ref(false)
const asking = ref(false)
const busy = ref(false)
const failed = ref(false)
const list = useCursorList<Imported>(async (cursor) => (await api.GET('/api/sophidora/1/imported-people', { params: { query: { cursor } } })).data)
if (session.user?.administrator) void list.restart()

function choose(chosen: Imported) {
  person.value = chosen
  matching.value = true
}
function ask() {
  failed.value = false
  asking.value = true
}
async function matchAll() {
  if (busy.value) return
  busy.value = true
  const { data } = await api.POST('/api/sophidora/1/imported-people/match').catch(() => ({ data: undefined }))
  busy.value = false
  failed.value = !data
  if (!data) return
  asking.value = false
  await list.restart()
}
</script>

<template>
  <PageHeader :title="t('nav.importedPeople')"><AppButton v-if="session.user?.administrator && list.items.length" @click="ask">{{ t('imported.matchAll') }}</AppButton></PageHeader>
  <EmptyState v-if="!session.user?.administrator" :title="t('imported.refused')" />
  <template v-else>
    <p class="mb-6 max-w-prose text-muted">{{ t('imported.text') }}</p>
    <LoadingSpinner v-if="list.state === 'loading'" />
    <EmptyState v-else-if="list.state === 'failed'" :title="t('error.title')" :text="t('error.text')"><AppButton @click="list.reload">{{ t('error.retry') }}</AppButton></EmptyState>
    <EmptyState v-else-if="list.items.length === 0" :title="t('imported.empty')" />
    <ul v-else role="list" class="divide-y divide-hair border-y border-hair">
      <li v-for="p in list.items" :key="p.id" class="flex flex-wrap items-center gap-x-6 gap-y-2 py-3">
        <div class="min-w-0 grow basis-60">
          <p class="font-bold wrap-anywhere"><bdi>{{ p.name }}</bdi></p>
          <p class="text-sm wrap-anywhere text-muted"><template v-if="p.email"><bdi>{{ p.email }}</bdi> · </template>{{ t('imported.versions', { number: p.versions }) }}</p>
          <p v-if="p.sameEmail" class="text-sm wrap-anywhere"><i18n-t keypath="imported.same" scope="global"><template #name><bdi class="font-bold">{{ p.sameEmail.name }}</bdi></template></i18n-t></p>
        </div>
        <AppButton @click="choose(p)">{{ t('imported.choose') }}<span class="sr-only">: {{ p.name }}</span></AppButton>
      </li>
    </ul>
    <ListPager :list="list" />
    <MatchDialog v-if="person" v-model:open="matching" :person="person" @saved="list.restart()" />
    <AppDialog v-model:open="asking" :title="t('imported.matchAll')">
      <p class="mb-2">{{ t('imported.matchAllText') }}</p>
      <p class="font-bold">{{ t('imported.final') }}</p>
      <div role="alert"><p v-if="failed" class="mt-2 font-bold text-accent">{{ t('error.connection') }}</p></div>
      <template #footer="{ close }">
        <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
        <AppButton variant="primary" :aria-busy="busy" @click="matchAll">{{ t(busy ? 'state.loading' : 'imported.match') }}</AppButton>
      </template>
    </AppDialog>
  </template>
</template>
