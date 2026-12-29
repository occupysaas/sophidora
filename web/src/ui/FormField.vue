<script setup lang="ts">
import { computed, provide, useId } from 'vue'
import { fieldKey } from './field'

// A label, one control such as TextInput and its messages. The three
// lines are always there, so that fields side by side stay level.
const props = defineProps<{ label: string; hint?: string; error?: string }>()
const id = useId()
// A label does this by itself for inputs, but not for the text editor.
const focus = () => document.getElementById(id)?.focus()
provide(fieldKey, {
  id,
  label: computed(() => props.label),
  describedBy: computed(() => [props.hint && `${id}-hint`, props.error && `${id}-error`].filter(Boolean).join(' ') || undefined),
  invalid: computed(() => !!props.error),
})
</script>

<template>
  <div class="form-item">
    <label :for="id" class="form-label font-bold wrap-anywhere" @click="focus"><bdi>{{ label }}</bdi></label>
    <div class="form-control min-w-0"><slot /></div>
    <div class="form-message text-sm wrap-anywhere">
      <p v-if="hint" :id="`${id}-hint`" class="text-muted">{{ hint }}</p>
      <!-- Always present, so screen readers announce an error that appears. -->
      <div role="alert">
        <p v-if="error" :id="`${id}-error`" class="font-bold text-accent">{{ error }}</p>
      </div>
    </div>
  </div>
</template>

<style>
.form-item {
  display: grid;
  min-width: 0;
  grid-template-rows: auto auto auto;
  align-content: start;
  padding-block-end: 1rem;
}
.form-item > .form-label {
  padding-block-end: 0.25rem;
}
.form-item > .form-message {
  padding-block-start: 0.25rem;
}
</style>
