<script setup lang="ts">
import { useTemplateRef } from 'vue'
import AppIcon, { type IconName } from './AppIcon.vue'

// With `to` it is a link to a page.
defineProps<{ icon: IconName; label: string; to?: string }>()
const button = useTemplateRef('button')
defineExpose({ focus: () => button.value?.focus() })
const classes = 'inline-flex size-11 shrink-0 cursor-pointer items-center justify-center rounded border border-transparent enabled:hover:border-current disabled:cursor-not-allowed disabled:opacity-40 aria-pressed:border-selected-rule aria-pressed:bg-selected aria-pressed:text-selected-ink [a]:hover:border-current'
</script>

<template>
  <RouterLink v-if="to" data-button :to="to" :aria-label="label" :title="label" :class="classes"><AppIcon :name="icon" /></RouterLink>
  <button v-else ref="button" type="button" :aria-label="label" :title="label" :class="classes"><AppIcon :name="icon" /></button>
</template>
