<script setup lang="ts">
import type { Command, EditorState } from 'prosemirror-state'
import { computed, ref, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AppButton from '../../ui/AppButton.vue'
import ChoiceMenu from '../../ui/ChoiceMenu.vue'
import FormActions from '../../ui/FormActions.vue'
import FormField from '../../ui/FormField.vue'
import FormRow from '../../ui/FormRow.vue'
import TextInput from '../../ui/TextInput.vue'
import { currentWidth, headers, setWidth, tableCommands, type TableCommand } from './commands'
import { narrowest, widest } from './widths'

// Appears while the cursor is in a table.
const props = defineProps<{ state: EditorState }>()
const emit = defineEmits<{ run: [command: Command]; close: [] }>()
const { t } = useI18n()
const has = computed(() => headers(props.state))
const possible = (...names: (TableCommand | 'width')[]) => names.filter((name) => name === 'width' || tableCommands[name](props.state)).map((name) => ({ value: name, label: labels.value[name] }))
const labels = computed(() => ({
  addRowBefore: t('table.addRowBefore'),
  addRowAfter: t('table.addRowAfter'),
  moveRowUp: t('table.moveRowUp'),
  moveRowDown: t('table.moveRowDown'),
  headerRow: has.value.row ? t('table.headerRowOff') : t('table.headerRow'),
  deleteRow: t('table.deleteRow'),
  addColumnBefore: t('table.addColumnBefore'),
  addColumnAfter: t('table.addColumnAfter'),
  moveColumnBack: t('table.moveColumnBack'),
  moveColumnOn: t('table.moveColumnOn'),
  width: t('table.width'),
  headerColumn: has.value.column ? t('table.headerColumnOff') : t('table.headerColumn'),
  deleteColumn: t('table.deleteColumn'),
  mergeCells: t('table.mergeCells'),
  splitCell: t('table.splitCell'),
  deleteTable: t('table.deleteTable'),
}))
const rows = computed(() => possible('addRowBefore', 'addRowAfter', 'moveRowUp', 'moveRowDown', 'headerRow', 'deleteRow'))
const columns = computed(() => possible('addColumnBefore', 'addColumnAfter', 'moveColumnBack', 'moveColumnOn', 'width', 'headerColumn', 'deleteColumn'))
const cells = computed(() => possible('mergeCells', 'splitCell', 'deleteTable'))

const sizing = ref(false)
const width = ref('')
const wrong = ref('')
const form = useTemplateRef<HTMLElement>('form')
watch(form, (row) => row?.querySelector('input')?.focus())
function choose(name: TableCommand | 'width') {
  if (name !== 'width') return emit('run', tableCommands[name])
  width.value = String(currentWidth(props.state) || '')
  wrong.value = ''
  sizing.value = true
}
function apply() {
  const size = Number(width.value)
  if (width.value && !(Number.isInteger(size) && size >= narrowest && size <= widest)) {
    wrong.value = t('table.widthWrong', { from: narrowest, to: widest })
    return
  }
  sizing.value = false
  emit('run', setWidth(size))
}
function close() {
  sizing.value = false
  emit('close')
}
</script>

<template>
  <div class="border-t border-hair">
    <div role="group" :aria-label="t('table.tools')" class="flex flex-wrap p-1">
      <ChoiceMenu start icon="rows" :label="t('table.rows')" :options="rows" @choose="choose" />
      <ChoiceMenu start icon="columns" :label="t('table.columns')" :options="columns" @choose="choose" />
      <ChoiceMenu start icon="cells" :label="t('table.cells')" :options="cells" @choose="choose" />
    </div>
    <div v-if="sizing" ref="form" class="border-t border-hair px-3 pt-2" @keydown.esc.stop.prevent="close" @keydown.enter="($event.target as HTMLElement).tagName === 'INPUT' && ($event.preventDefault(), apply())">
      <FormRow>
        <FormField :label="t('table.widthOf')" :hint="t('table.widthHint')" :error="wrong"><TextInput v-model="width" type="number" :min="narrowest" :max="widest" autocomplete="off" /></FormField>
        <FormActions>
          <AppButton @click="apply">{{ t('table.widthSet') }}</AppButton>
          <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
        </FormActions>
      </FormRow>
    </div>
  </div>
</template>
