<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { navigation } from '../router'
const { t } = useI18n()
</script>

<template>
  <ul class="grid gap-1">
    <li v-for="page in navigation" :key="page.path">
      <RouterLink
        :to="page.path"
        class="flex min-h-11 items-center border-s-4 border-transparent px-4 font-bold hover:bg-tag focus-visible:-outline-offset-3 aria-[current=page]:border-selected-rule aria-[current=page]:bg-selected aria-[current=page]:text-selected-ink"
      >
        {{ t(page.meta.title) }}
      </RouterLink>
    </li>
  </ul>
</template>
