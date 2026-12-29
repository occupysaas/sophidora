<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref, useId, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { people } from '../app/people'
import { findPages, mention, pageLink } from '../links/links'
import type { Node } from './doc'
import type { Asked } from './suggest'

// The pages or people to choose from while someone types in the text. The focus
// stays there, so the editor sends the keys to `keys`.
const props = defineProps<{ asked: Asked; at: () => { left: number; top: number; bottom: number } }>()
const emit = defineEmits<{ choose: [json: Node]; active: [id: string | undefined] }>()
const { t } = useI18n()
const id = useId()
const list = useTemplateRef<HTMLElement>('list')
const options = ref<{ key: string; label: string; detail?: string; json: Node }[]>([])
const active = ref(0)

let controller: AbortController | undefined
let timer: number | undefined
watch(() => [props.asked.kind, props.asked.query] as const, ([kind, query]) => {
  clearTimeout(timer)
  controller?.abort()
  const { signal } = (controller = new AbortController())
  timer = window.setTimeout(async () => {
    try {
      const found = kind === 'page'
        ? (await findPages(query, signal, 8)).map((p) => ({ key: p.id, label: p.title, detail: p.spaceName, json: pageLink(p) }))
        : (await people(query, signal)).options.slice(0, 8).map((p) => ({ key: p.value, label: p.label, json: mention(p.value, p.label) }))
      if (signal.aborted) return
      options.value = found
      active.value = 0
    } catch {
      // Typing goes on without them.
      if (!signal.aborted) options.value = []
    }
  }, query ? 150 : 0)
}, { immediate: true })
watch([options, active], async () => {
  emit('active', options.value.length ? `${id}-${active.value}` : undefined)
  await nextTick()
  list.value?.querySelector('[aria-selected=true]')?.scrollIntoView({ block: 'nearest' })
})

const place = ref({})
function move() {
  const { left, top, bottom } = props.at()
  const up = innerHeight - bottom < 240 && top > innerHeight - bottom
  place.value = { left: `${Math.max(8, Math.min(left, innerWidth - 296))}px`, top: `${up ? top : bottom}px`, transform: up ? 'translateY(-100%)' : undefined }
}
watch(() => props.asked.from, () => void nextTick(move))
onMounted(() => {
  move()
  addEventListener('scroll', move, true)
  addEventListener('resize', move)
})
onBeforeUnmount(() => {
  clearTimeout(timer)
  controller?.abort()
  emit('active', undefined)
  removeEventListener('scroll', move, true)
  removeEventListener('resize', move)
})

/** Whether it used the key. */
function keys(event: KeyboardEvent): boolean {
  const size = options.value.length
  if (!size || event.isComposing || event.ctrlKey || event.metaKey || event.altKey || event.shiftKey) return false
  if (event.key === 'ArrowDown') active.value = (active.value + 1) % size
  else if (event.key === 'ArrowUp') active.value = (active.value + size - 1) % size
  else if (event.key === 'Enter' || event.key === 'Tab') emit('choose', options.value[active.value]!.json)
  else return false
  return true
}
defineExpose({ keys })
</script>

<template>
  <div v-if="options.length" class="fixed z-50 max-h-56 w-72 overflow-y-auto rounded border border-rule bg-bg text-ink shadow-lg" :style="place" @mousedown.prevent>
    <ul :id="id" ref="list" role="listbox" :aria-label="t(asked.kind === 'page' ? 'links.pages' : 'links.people')">
      <li v-for="(o, i) in options" :id="`${id}-${i}`" :key="o.key" role="option" :aria-selected="active === i" class="min-h-11 cursor-pointer px-3 py-2 wrap-anywhere hover:bg-accent-soft aria-selected:bg-selected aria-selected:text-selected-ink" @click="emit('choose', o.json)">
        <bdi>{{ o.label }}</bdi><span v-if="o.detail" class="block text-sm"><bdi>{{ o.detail }}</bdi></span>
      </li>
    </ul>
  </div>
  <p role="status" class="sr-only">{{ options.length ? t('picker.suggested', { count: options.length }) : '' }}</p>
</template>
