<script setup lang="ts">
import { onBeforeUnmount, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { useNewsStore } from '../stores/news'
import IconButton from '../ui/IconButton.vue'

const { t } = useI18n()
const route = useRoute()
const news = useNewsStore()
const look = () => document.visibilityState === 'visible' && void news.count()
watch(() => route.path, look, { immediate: true })
const timer = setInterval(look, 60_000)
document.addEventListener('visibilitychange', look)
onBeforeUnmount(() => {
  clearInterval(timer)
  document.removeEventListener('visibilitychange', look)
})
</script>

<template>
  <span class="relative inline-flex">
    <IconButton to="/notifications" icon="bell" :label="news.unread ? t('notifications.unread', { count: news.unread >= 100 ? '99+' : news.unread }) : t('notifications.title')" />
    <span v-if="news.unread" aria-hidden="true" class="pointer-events-none absolute inset-e-0 top-0 min-w-5 rounded-full bg-white px-1 text-center text-xs leading-5 font-bold text-black">{{ news.unread >= 100 ? '99+' : news.unread }}</span>
  </span>
</template>
