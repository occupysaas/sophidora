<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { useNewsStore } from '../stores/news'
import AppButton from '../ui/AppButton.vue'
import CheckBox from '../ui/CheckBox.vue'
import { useCursorList } from '../ui/cursorList'
import EmptyState from '../ui/EmptyState.vue'
import ListPager from '../ui/ListPager.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'

const { t, locale } = useI18n()
const news = useNewsStore()
const unread = ref(false)
const list = useCursorList<Schemas['Notification']>(async (cursor) => (await api.GET('/api/sophidora/1/notifications', { params: { query: { limit: 25, cursor, ...(unread.value && { unread: true }) } } })).data)
watch(unread, () => void list.restart(), { immediate: true })

const names = { created: 'notification.created', edited: 'notification.edited', commented: 'notification.commented', mentioned: 'notification.mentioned' }
const date = (value: string) => new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(value))

const busy = ref(false)
const failed = ref(false)
/** Only those up to the newest one here. Later ones weren't seen yet. */
let newest: string | undefined
watch(() => list.items, (items) => {
  if (!list.hasPrevious && items[0]) newest = items[0].id
})
async function readAll() {
  if (busy.value || !newest) return
  busy.value = true
  failed.value = !await news.read({ through: newest })
  busy.value = false
  if (!failed.value) await list.restart()
}
</script>

<template>
  <PageHeader :title="t('notifications.title')"><AppButton v-if="news.unread" :aria-busy="busy" @click="readAll">{{ t(busy ? 'state.loading' : 'notifications.readAll') }}</AppButton></PageHeader>
  <div role="alert"><p v-if="failed" class="mb-4 font-bold text-accent">{{ t('error.connection') }}</p></div>
  <CheckBox v-model="unread" :label="t('notifications.onlyUnread')" class="mb-4 w-fit" />
  <LoadingSpinner v-if="list.state === 'loading'" />
  <EmptyState v-else-if="list.state === 'failed'" :title="t('error.title')" :text="t('error.text')"><AppButton @click="list.reload">{{ t('error.retry') }}</AppButton></EmptyState>
  <EmptyState v-else-if="!list.items.length" :title="t('notifications.none')" :text="t('notifications.noneText')" />
  <ul v-else role="list" class="divide-y divide-hair border-y border-hair">
    <li v-for="n in list.items" :key="n.id" class="border-s-4 px-4 py-3 wrap-anywhere" :class="n.read ? 'border-s-transparent' : 'border-s-selected-rule'">
      <p><i18n-t :keypath="names[n.kind]" scope="global"><template #actor><bdi>{{ n.actorName }}</bdi></template></i18n-t></p>
      <RouterLink :to="{ path: `/pages/${n.pageId}`, query: n.commentId ? { comment: n.commentId } : {} }" class="inline-block py-1 hover:underline" :class="{ 'font-bold': !n.read }"><bdi>{{ n.title }}</bdi></RouterLink>
      <p class="flex flex-wrap gap-x-4 text-sm text-muted">
        <span v-if="!n.read" class="font-bold text-ink">{{ t('notifications.new') }}</span>
        <bdi>{{ n.spaceName }}</bdi><time :datetime="n.createdAt">{{ date(n.createdAt) }}</time>
      </p>
    </li>
  </ul>
  <ListPager :list="list" />
</template>
