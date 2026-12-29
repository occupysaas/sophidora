<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Schemas } from '../api/client'
import { compare, shorten } from './compare'

// What changed between two versions. Lines and underlines say it too, not only colors.
// Our own words are in <bdi>, so that only the page's text sets a line's direction.
const props = defineProps<{ before: Schemas['PageDocument']; after: Schemas['PageDocument'] }>()
const { t } = useI18n()
const changes = computed(() => shorten(compare(props.before.document, props.after.document)))
const renamed = computed(() => props.before.title !== props.after.title)
const nothing = computed(() => !renamed.value && changes.value.every((c) => typeof c === 'number'))
</script>

<template>
  <p v-if="nothing" class="text-muted">{{ t('history.noChanges') }}</p>
  <div v-else class="grid gap-1 leading-relaxed">
    <p v-if="renamed" class="mb-2"><span class="text-muted">{{ t('page.title') }}: </span><del class="change-removed"><bdi>{{ before.title }}</bdi></del> <ins class="change-added"><bdi>{{ after.title }}</bdi></ins></p>
    <template v-for="(change, i) in changes" :key="i">
      <p v-if="typeof change === 'number'" class="py-1 text-sm text-muted">{{ t('history.unchanged', { count: change }) }}</p>
      <p v-else-if="change.type === 'changed'" class="border-s-4 border-hair ps-3" dir="auto">
        <bdi class="sr-only">{{ t('history.changed') }}: </bdi>
        <template v-for="(piece, n) in change.pieces" :key="n"><del v-if="piece.type === 'removed'" class="change-removed">{{ piece.text }}</del><ins v-else-if="piece.type === 'added'" class="change-added">{{ piece.text }}</ins><template v-else>{{ piece.text }}</template></template>
        <bdi v-if="change.formatting" class="ms-2 text-sm text-muted">({{ t('history.formatting') }})</bdi>
      </p>
      <p v-else-if="change.type === 'added'" class="border-s-4 border-selected-rule ps-3" dir="auto"><bdi class="sr-only">{{ t('history.added') }}: </bdi><ins class="change-added">{{ change.text || '¶' }}</ins></p>
      <p v-else-if="change.type === 'removed'" class="border-s-4 border-accent ps-3" dir="auto"><bdi class="sr-only">{{ t('history.removed') }}: </bdi><del class="change-removed">{{ change.text || '¶' }}</del></p>
      <p v-else class="border-s-4 border-transparent ps-3" dir="auto">{{ change.text }}</p>
    </template>
  </div>
</template>

<style>
.change-added { background: var(--selected); color: var(--selected-ink); text-decoration: underline; }
.change-removed { background: var(--accent-soft); color: var(--accent); text-decoration: line-through; }
.change-added, .change-removed { white-space: pre-wrap; overflow-wrap: anywhere; }
</style>
