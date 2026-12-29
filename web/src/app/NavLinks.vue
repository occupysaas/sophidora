<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { navigation } from '../router'
import { useSessionStore } from '../stores/session'
const { t } = useI18n()
const session = useSessionStore()
const pages = computed(() => navigation.filter((page) => !page.meta.administrators || session.user?.administrator))
</script>

<template>
  <ul class="grid gap-1">
    <li v-for="page in pages" :key="page.path">
      <RouterLink
        :to="page.path"
        class="flex min-h-11 items-center border-s-4 border-transparent px-4 font-bold hover:bg-tag focus-visible:-outline-offset-3 aria-[current=page]:border-selected-rule aria-[current=page]:bg-selected aria-[current=page]:text-selected-ink"
      >
        {{ t(page.meta.title) }}
      </RouterLink>
    </li>
  </ul>
</template>
