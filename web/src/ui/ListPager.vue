<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import AppButton from './AppButton.vue'
import type { CursorList } from './cursorList'

// Moves through a list from useCursorList. It isn't there for a short list.
defineProps<{ list: CursorList<unknown> }>()
const { t } = useI18n()
</script>

<template>
  <nav v-if="list.hasPrevious || list.hasNext" :aria-label="t('pager.label')" class="mt-6 flex gap-2">
    <AppButton :disabled="!list.hasPrevious" @click="list.previous()">{{ t('pager.previous') }}</AppButton>
    <AppButton :disabled="!list.hasNext" @click="list.next()">{{ t('pager.next') }}</AppButton>
  </nav>
</template>
