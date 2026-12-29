<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, shallowRef, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Schemas } from '../api/client'
import DocumentView from '../pages/DocumentView'
import AppButton from '../ui/AppButton.vue'
import { selectionIn } from './selection'

// The text of a page, where someone can open the comments on it, and select a
// part of it to comment on.
const props = defineProps<{ document: Schemas['PageDocument'] }>()
const emit = defineEmits<{ open: [id: string]; write: [selection: Schemas['TextSelection']] }>()
const { t } = useI18n()
const root = useTemplateRef<HTMLElement>('root')
const selection = shallowRef<Schemas['TextSelection']>()
const place = ref({ top: '0', left: '0' })

let timer: number | undefined
function look() {
  clearTimeout(timer)
  // Not at each step while someone is still selecting.
  timer = window.setTimeout(() => {
    selection.value = root.value && props.document.canComment ? selectionIn(root.value, props.document.document) : undefined
    if (!selection.value) return
    const [box, all] = [[...getSelection()!.getRangeAt(0).getClientRects()].at(-1), root.value!.getBoundingClientRect()]
    if (!box) return (selection.value = undefined)
    // Below the end of it: phones have a menu of their own above.
    place.value = { top: `${box.bottom - all.top + 8}px`, left: `${Math.max(0, Math.min(box.right - all.left - 64, all.width - 176))}px` }
  }, 200)
}
onMounted(() => document.addEventListener('selectionchange', look))
onBeforeUnmount(() => {
  clearTimeout(timer)
  document.removeEventListener('selectionchange', look)
})
function write() {
  // It can be another one since the button came.
  const chosen = selectionIn(root.value!, props.document.document) ?? selection.value!
  getSelection()?.removeAllRanges()
  selection.value = undefined
  emit('write', chosen)
}
function click(event: MouseEvent) {
  const target = event.target as Element
  if (target.closest('a, button, summary') || !getSelection()?.isCollapsed) return
  const id = target.closest<HTMLElement>('[data-comment]')?.dataset.comment
  if (id) emit('open', id)
}
</script>

<template>
  <div ref="root" class="relative" @click="click">
    <!-- First, or a selection that ends after the text would have it in it. -->
    <AppButton v-if="selection" class="absolute! z-10 select-none shadow-lg" :style="place" @mousedown.prevent @click.stop="write">{{ t('right.comment') }}</AppButton>
    <DocumentView whole :document="document.document" :page="document.id" :comments="document.comments" />
  </div>
</template>
