<script setup lang="ts">
import { computed, nextTick, onMounted, provide, reactive, ref, useId, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useUnsaved } from '../app/unsaved'
import AppButton from './AppButton.vue'
import IconButton from './IconButton.vue'
import { dialogSearch } from './search'

// The one dialog. Only the X, Escape and its own buttons close it: a click
// outside does nothing. With `dirty`, the X and Escape ask first. `side` makes
// it a full-height panel at the start edge. `wide` is for long forms. The footer
// gets `close`, which asks first like the X.
// `large` is for a page or many settings. It fills the window of a phone. Another
// dialog can stand in the content, after a form and not inside it.
const props = defineProps<{ title: string; dirty?: boolean; side?: boolean; wide?: boolean; large?: boolean }>()
const open = defineModel<boolean>('open', { required: true })
const { t } = useI18n()
// Text in a SearchInput with nothing chosen is unsaved too.
const pending = reactive(new Set<string>())
provide(dialogSearch, { open, pending })
const dirty = computed(() => !!props.dirty || pending.size > 0)
const id = useId()
const dialog = useTemplateRef<HTMLDialogElement>('dialog')
const body = useTemplateRef<HTMLElement>('body')
const asking = ref(false)
// Without a field to start at, the text is read out with the title.
const described = ref(false)
// Closed dialogs inside this one have fields too.
const firstField = () => [...body.value?.querySelectorAll<HTMLElement>(':is(input, select, textarea, a[href]):not(:disabled)') ?? []].find(field => field.checkVisibility())
useUnsaved(() => open.value && dirty.value)

// The browser traps focus, makes the page behind inert and gives focus back.
async function sync() {
  await nextTick()
  if (!dialog.value) return
  if (open.value && !dialog.value.open) {
    asking.value = false
    dialog.value.showModal()
    const field = firstField()
    described.value = !field
    field?.focus()
  } else if (!open.value && dialog.value.open) dialog.value.close()
}
watch(open, sync)
onMounted(sync)

let before: Element | null = null
async function requestClose() {
  if (!dirty.value) open.value = false
  else if (!asking.value) {
    before = document.activeElement
    asking.value = true
    await nextTick()
    dialog.value?.querySelector<HTMLElement>('[data-keep]')?.focus()
  }
}
async function keepEditing() {
  asking.value = false
  await nextTick()
  // The footer's own buttons were replaced by the question.
  const back = before?.checkVisibility() ? before : firstField() 
  if (back instanceof HTMLElement) back.focus()
}
defineExpose({ requestClose })
// An upload can finish while the discard question is open.
watch(dirty, (dirty) => {
  if (!dirty && asking.value && open.value) void keepEditing()
})
// Browsers let a page refuse to close a dialog only once. A second Escape would
// lose the changes, so it must not get that far. Keys also arrive here from a
// dialog inside this one, which takes care of them itself.
function onEscape(event: KeyboardEvent) {
  if ((event.target as Element).closest('dialog') !== dialog.value) return
  if (!dirty.value || event.isComposing || event.defaultPrevented) return
  event.preventDefault()
  void requestClose()
}
const onClose = () => (open.value = false)
const sizes = () => props.large
  ? 'm-auto h-[min(48rem,calc(100dvh-2rem))] max-h-none w-[calc(100vw-2rem)] max-w-5xl rounded border max-sm:m-0 max-sm:h-dvh max-sm:w-full max-sm:max-w-none max-sm:rounded-none max-sm:border-0'
  : ['m-auto max-h-[calc(100dvh-2rem)] w-[calc(100vw-2rem)] rounded border', props.wide ? 'max-w-3xl' : 'max-w-xl']
</script>

<template>
  <dialog
    ref="dialog"
    :aria-labelledby="id"
    :aria-describedby="described ? `${id}-text` : undefined"
    :class="side ? 'h-dvh max-h-none w-72 max-w-none border-e-4' : sizes()"
    class="flex-col border-rule bg-bg text-ink backdrop:bg-black/50 open:flex"
    @keydown.esc="onEscape"
    @cancel.self.prevent="requestClose"
    @close.self="onClose"
  >
    <header class="flex items-center gap-4 p-4">
      <h2 :id="id" class="min-w-0 grow text-lg"><slot name="title">{{ title }}</slot></h2>
      <IconButton icon="close" :label="t('action.close')" @click="requestClose" />
    </header>
    <!-- In a very low window, such as at 400% zoom, the whole dialog scrolls. -->
    <div :id="`${id}-text`" ref="body" class="min-h-0 grow overflow-y-auto px-4 pt-1 pb-4 [@media(height<30rem)]:shrink-0 [@media(height<30rem)]:overflow-y-visible"><slot /></div>
    <footer v-if="asking" class="flex flex-wrap items-center justify-end gap-2 border-t border-rule bg-accent-soft p-4">
      <p role="alert" class="grow font-bold">{{ t('dialog.discardQuestion') }}</p>
      <AppButton data-keep @click="keepEditing">{{ t('dialog.keepEditing') }}</AppButton>
      <AppButton variant="danger" @click="open = false">{{ t('dialog.discard') }}</AppButton>
    </footer>
    <footer v-else-if="$slots.footer" class="flex flex-wrap items-center justify-end gap-2 border-t border-rule p-4"><slot name="footer" :close="requestClose" /></footer>
  </dialog>
</template>
