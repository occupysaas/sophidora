<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useTreeStore } from '../stores/tree'
import TreeBranch from './TreeBranch.vue'

// The sidebar's part for the space that is open.
const { t } = useI18n()
const tree = useTreeStore()
</script>

<template>
  <section v-if="tree.space" class="mt-4 border-t border-hair pt-4 pe-2">
    <RouterLink :to="tree.space._links.webui" class="mb-1 flex min-h-11 items-center px-4 font-bold wrap-anywhere hover:bg-tag focus-visible:-outline-offset-3"><bdi class="min-w-0">{{ tree.space.name }}</bdi></RouterLink>
    <div role="group" :aria-label="t('tree.label')"><TreeBranch :space="tree.space.id" /></div>
  </section>
</template>
