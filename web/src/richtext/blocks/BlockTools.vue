<script setup lang="ts">
import type { Command, EditorState } from 'prosemirror-state'
import { computed, reactive, ref, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AppButton from '../../ui/AppButton.vue'
import FormActions from '../../ui/FormActions.vue'
import FormField from '../../ui/FormField.vue'
import FormRow from '../../ui/FormRow.vue'
import IconButton from '../../ui/IconButton.vue'
import SelectInput from '../../ui/SelectInput.vue'
import TextInput from '../../ui/TextInput.vue'
import { colourNames, colourOf, colours, isPanel, layoutNames, layouts, panelNames, panels, setting, withSetting, type Layout } from './blocks'
import { change, currentBlock, remove, setColumns } from './commands'
import GidoraBlockDialog from './GidoraBlockDialog.vue'

// Names the block with the cursor. Its settings open below, as they would cover
// the text on a phone.
const props = defineProps<{ state: EditorState }>()
const emit = defineEmits<{ run: [command: Command]; close: [] }>()
const { t } = useI18n()
const block = computed(() => currentBlock(props.state))
const name = computed(() => {
  const { kind, attrs } = block.value!
  if (kind === 'panel') return t(isPanel(attrs.name) ? panelNames[attrs.name] : 'blocks.panel')
  return t(({ expand: 'blocks.expand', status: 'blocks.status', toc: 'blocks.toc', children: 'blocks.children', gidora: 'gidora.issuesBlock', columns: 'blocks.columns', code: 'editor.codeBlock' } as const)[kind])
})
const open = ref(false)
const gidoraDialog = ref(false)
const fields = useTemplateRef<HTMLElement>('fields')
watch(fields, (row) => row?.querySelector<HTMLElement>('input, select')?.focus())
watch(() => `${block.value?.at} ${block.value?.kind}`, () => {
  open.value = false
  gidoraDialog.value = false
})
function close() {
  open.value = false
  gidoraDialog.value = false
  emit('close')
}
function editBlock() {
  if (block.value?.kind === 'gidora') {
    gidoraDialog.value = true
    return
  }
  if (open.value) close()
  else open.value = true
}
function saveGidora(jql: string, maxIssues: number) {
  const now = block.value
  if (!now || now.kind !== 'gidora') return
  let next = withSetting(now.attrs, 'jqlQuery', jql)
  next = withSetting(next, 'jql', '')
  next = withSetting(next, 'maximumIssues', String(maxIssues))
  gidoraDialog.value = false
  emit('run', change(now, next))
}
const form = reactive({ kind: '', title: '', colour: '', level: '', columns: '', language: '' })
watch(() => (block.value ? JSON.stringify([open.value, block.value.at, block.value.kind, block.value.attrs]) : ''), () => {
  if (!block.value) return
  const { attrs } = block.value
  form.kind = String(attrs.name ?? '')
  form.title = setting(attrs, 'title')
  form.colour = colourOf(attrs)
  form.level = String(Math.min(6, Number(setting(attrs, 'maxLevel')) || 6))
  form.columns = String(attrs.columns ?? 'single')
  form.language = String(attrs.language ?? '')
}, { immediate: true })

const kinds = computed(() => panels.map((value) => ({ value, label: t(panelNames[value]) })))
const colourOptions = computed(() => colours.map((value) => ({ value, label: t(colourNames[value]) })))
const levels = [1, 2, 3, 4, 5, 6].map((n) => ({ value: String(n), label: String(n) }))
/** With the one that the page has, if we don't know it. */
const withOwn = (all: { value: string; label: string }[], own: unknown) => (typeof own === 'string' && own && !all.some((o) => o.value === own) ? [...all, { value: own, label: own }] : all)
const columnOptions = computed(() => withOwn((Object.keys(layouts) as Layout[]).map((value) => ({ value, label: t(layoutNames[value]) })), block.value?.attrs.columns))
const languages = ['bash', 'c', 'cpp', 'csharp', 'css', 'diff', 'go', 'html', 'java', 'javascript', 'json', 'kotlin', 'php', 'powershell', 'python', 'ruby', 'rust', 'sql', 'swift', 'typescript', 'xml', 'yaml']
const languageOptions = computed(() => [{ value: '', label: t('blocks.noLanguage') }, ...withOwn(languages.map((value) => ({ value, label: value })), block.value?.attrs.language)])

function apply() {
  const now = block.value!
  close()
  const title = form.title.trim()
  switch (now.kind) {
    case 'columns': return form.columns in layouts && form.columns !== now.attrs.columns && emit('run', setColumns(now, form.columns as Layout))
    case 'code': return emit('run', change(now, { language: form.language }))
    case 'panel': return emit('run', change(now, withSetting({ ...now.attrs, name: form.kind }, 'title', title)))
    case 'expand': return emit('run', change(now, withSetting(now.attrs, 'title', title)))
    case 'status': return emit('run', change(now, withSetting(form.colour === colourOf(now.attrs) ? now.attrs : withSetting(now.attrs, 'colour', form.colour), 'title', title)))
    case 'toc': return emit('run', change(now, withSetting(now.attrs, 'maxLevel', form.level === '6' ? '' : form.level)))
  }
}
</script>

<template>
  <div v-if="block" role="group" :aria-label="t('blocks.settings')" class="border-t border-hair">
    <div class="flex items-center px-1">
      <span class="grow px-2 text-sm font-bold">{{ name }}</span>
      <IconButton v-if="block.kind !== 'children'" icon="edit" :label="t('blocks.change')" :aria-expanded="block.kind === 'gidora' ? gidoraDialog : open" @mousedown.prevent @click="editBlock" />
      <IconButton icon="trash" :label="t('blocks.remove')" @mousedown.prevent @click="emit('run', remove(block))" />
    </div>
    <GidoraBlockDialog
      v-if="block.kind === 'gidora'"
      v-model:open="gidoraDialog"
      editing
      :initial-jql="setting(block.attrs, 'jqlQuery') || setting(block.attrs, 'jql')"
      :initial-max="Number(setting(block.attrs, 'maximumIssues')) || 20"
      @save="saveGidora"
    />
    <div v-if="open" ref="fields" class="border-t border-hair px-3 pt-2" @keydown.esc.stop.prevent="close" @keydown.enter="($event.target as HTMLElement).tagName === 'INPUT' && ($event.preventDefault(), apply())">
      <FormRow>
        <FormField v-if="block.kind === 'panel'" :label="t('blocks.kind')"><SelectInput v-model="form.kind" :options="kinds" /></FormField>
        <FormField v-if="block.kind === 'panel' || block.kind === 'expand'" :label="t('blocks.title')"><TextInput v-model="form.title" maxlength="200" dir="auto" autocomplete="off" /></FormField>
        <template v-if="block.kind === 'status'">
          <FormField :label="t('blocks.statusText')"><TextInput v-model="form.title" maxlength="100" dir="auto" autocomplete="off" /></FormField>
          <FormField :label="t('blocks.colour')"><SelectInput v-model="form.colour" :options="colourOptions" /></FormField>
        </template>
        <FormField v-if="block.kind === 'toc'" :label="t('blocks.level')"><SelectInput v-model="form.level" :options="levels" /></FormField>
        <FormField v-if="block.kind === 'columns'" :label="t('blocks.columns')"><SelectInput v-model="form.columns" :options="columnOptions" /></FormField>
        <FormField v-if="block.kind === 'code'" :label="t('blocks.language')"><SelectInput v-model="form.language" :options="languageOptions" /></FormField>
        <FormActions>
          <AppButton @click="apply">{{ t('blocks.apply') }}</AppButton>
          <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
        </FormActions>
      </FormRow>
    </div>
  </div>
</template>
