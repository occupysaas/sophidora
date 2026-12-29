<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import { useCursorList } from '../ui/cursorList'
import EmptyState from '../ui/EmptyState.vue'
import ListPager from '../ui/ListPager.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import GroupDialog from './GroupDialog.vue'
import NameDialog from './NameDialog.vue'

// For administrators. The server refuses everyone else too.
const { t } = useI18n()
const session = useSessionStore()
const creating = ref(false)
const showing = ref(false)
const group = ref<Schemas['Group']>()
const list = useCursorList<Schemas['Group']>(async (cursor) => (await api.GET('/api/sophidora/1/groups', { params: { query: { cursor } } })).data)
if (session.user?.administrator) void list.restart()

function show(chosen: Schemas['Group']) {
  group.value = chosen
  showing.value = true
}
function created(made: Schemas['Group']) {
  void list.restart()
  show(made)
}
function renamed(changed: Schemas['Group']) {
  group.value = changed
  void list.reload()
}
</script>

<template>
  <PageHeader :title="t('nav.groups')"><AppButton v-if="session.user?.administrator" variant="primary" @click="creating = true">{{ t('groups.create') }}</AppButton></PageHeader>
  <EmptyState v-if="!session.user?.administrator" :title="t('groups.refused')" />
  <template v-else>
    <p class="mb-6 max-w-prose text-muted">{{ t('groups.text') }}</p>
    <LoadingSpinner v-if="list.state === 'loading'" />
    <EmptyState v-else-if="list.state === 'failed'" :title="t('error.title')" :text="t('error.text')"><AppButton @click="list.reload">{{ t('error.retry') }}</AppButton></EmptyState>
    <EmptyState v-else-if="list.items.length === 0" :title="t('groups.empty')" />
    <ul v-else role="list" class="divide-y divide-hair border-y border-hair">
      <li v-for="g in list.items" :key="g.id">
        <button type="button" class="min-h-11 w-full cursor-pointer px-2 py-3 text-start font-bold wrap-anywhere hover:bg-tag focus-visible:-outline-offset-3" @click="show(g)"><bdi>{{ g.name }}</bdi></button>
      </li>
    </ul>
    <ListPager :list="list" />
    <NameDialog v-model:open="creating" @saved="created" />
    <GroupDialog v-if="group" v-model:open="showing" :group="group" @renamed="renamed" @deleted="list.restart()" />
  </template>
</template>
