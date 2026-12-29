<script setup lang="ts">
import { toggleMark } from 'prosemirror-commands'
import type { Node as EditorNode } from 'prosemirror-model'
import { EditorState, type Command } from 'prosemirror-state'
import { EditorView, type NodeView } from 'prosemirror-view'
import { computed, h, inject, onBeforeUnmount, onMounted, provide, ref, render, shallowRef, useTemplateRef, watch, type VNodeChild } from 'vue'
import { useI18n } from 'vue-i18n'
import { drawing } from '../pages/DocumentView'
import type { IconName } from '../ui/AppIcon.vue'
import AppButton from '../ui/AppButton.vue'
import { fieldKey } from '../ui/field'
import FormActions from '../ui/FormActions.vue'
import FormField from '../ui/FormField.vue'
import FormRow from '../ui/FormRow.vue'
import IconButton from '../ui/IconButton.vue'
import SelectInput from '../ui/SelectInput.vue'
import TextInput from '../ui/TextInput.vue'
import { addRule, around, asAddress, currentLink, currentList, currentStyle, hasMark, inCode, indent, outdent, plugins, redo, setLink, setStyle, toggleList, toggleQuote, undo } from './commands'
import type { Doc, Node } from './doc'
import { fromEditor, schema, toEditor } from './schema'
import { useToolbar } from './toolbar'

// Edits the text of a page, inside a FormField. Adapted from Gidora. It takes the
// document once, when it appears, and only one that `toEditor` can take. `read`
// gives what it is now: making that at each key would be slow on a long page.
const props = defineProps<{ document: Doc; busy?: boolean }>()
const emit = defineEmits<{ change: [] }>()
const { t } = useI18n()
const field = inject(fieldKey)
provide(fieldKey, undefined) // the field's label is for the text, not for the tools
const page = useTemplateRef<HTMLElement>('page')
const { nodes: n, marks: m } = schema
const start = toEditor(props.document)!
const state = shallowRef(EditorState.create({ doc: start.doc, plugins }))
let view: EditorView | undefined
defineExpose({ read: () => fromEditor(state.value.doc, start.added), focus: () => view?.focus() })

const { block, piece } = drawing(t)
/** What the editor can't change looks as it does on the page. */
const placeholder = (tag: string, draw: (node: Node) => VNodeChild) => (node: EditorNode): NodeView => {
  const dom = document.createElement(tag)
  render(h(tag, [draw(node.attrs.json as Node)]), dom)
  return { dom, ignoreMutation: () => true, destroy: () => render(null, dom) }
}
function macro(node: EditorNode): NodeView {
  const dom = Object.assign(document.createElement('div'), { className: 'page-macro' })
  const name = Object.assign(document.createElement('p'), { className: 'page-macro-name', contentEditable: 'false', dir: 'ltr', textContent: String(node.attrs.extra?.name ?? '') })
  const contentDOM = document.createElement('div')
  dom.append(name, contentDOM)
  return { dom, contentDOM }
}
function taskItem(first: EditorNode, view: EditorView, at: () => number | undefined): NodeView {
  let node = first
  const dom = document.createElement('li')
  const box = Object.assign(document.createElement('input'), { type: 'checkbox', contentEditable: 'false' })
  const contentDOM = document.createElement('div')
  const show = () => {
    box.checked = node.attrs.status === 'complete'
    box.setAttribute('aria-label', t('page.taskDone'))
  }
  box.addEventListener('change', () => {
    const pos = at()
    if (pos !== undefined && view.editable) view.dispatch(view.state.tr.setNodeAttribute(pos, 'status', box.checked ? 'complete' : 'incomplete'))
    else show()
  })
  show()
  dom.append(box, contentDOM)
  return {
    dom,
    contentDOM,
    stopEvent: (event) => event.target === box,
    ignoreMutation: (change) => !contentDOM.contains(change.target),
    update(now) {
      if (now.type !== n.taskItem) return false
      node = now
      show()
      return true
    },
  }
}

const problem = ref('')
/** Characters that no page can have. Word puts some of them into its text. */
const clean = (text: string) => text.replace(/\v/g, '\n').replace(/[\0-\x08\f\x0e-\x1f\ufffe\uffff]/g, '')
onMounted(() => {
  view = new EditorView(page.value!, {
    state: state.value,
    nodeViews: { macro, taskItem, unknownInline: placeholder('span', piece), unknownBlock: placeholder('div', block) },
    editable: () => !props.busy,
    attributes: () => ({
      class: 'page-text',
      role: 'textbox',
      'aria-multiline': 'true',
      ...(field && { id: field.id, 'aria-label': field.label.value, 'aria-invalid': String(field.invalid.value) }),
      ...(field?.describedBy.value && { 'aria-describedby': field.describedBy.value }),
    }),
    dispatchTransaction(tr) {
      state.value = state.value.apply(tr)
      view!.updateState(state.value)
      if (!tr.docChanged) return
      problem.value = ''
      emit('change')
    },
    transformPastedHTML: clean,
    transformPastedText: clean,
    handleDOMEvents: {
      // Otherwise the browser would leave the page and open the file.
      drop(_view, event) {
        if (!event.dataTransfer?.files.length || view!.dragging) return false
        event.preventDefault()
        problem.value = t('editor.noFiles')
        return true
      },
    },
    handlePaste(_view, event) {
      const text = event.clipboardData?.getData('text/plain').trim() ?? ''
      // Text from a spreadsheet comes with a picture of itself.
      if (!text && event.clipboardData?.files.length) {
        problem.value = t('editor.noFiles')
        return true
      }
      // Pasting only an address makes a link, of the selected text if there is any.
      return /^https?:\/\/\S+$/.test(text) && !inCode(state.value) && run(setLink(text))
    },
  })
})
onBeforeUnmount(() => view?.destroy())
watch(() => [field?.label.value, field?.invalid.value, field?.describedBy.value, props.busy], () => view?.setProps({}))

function run(command: Command) {
  const done = command(state.value, view!.dispatch)
  view!.focus()
  return done
}

interface Tool {
  icon: IconName
  label: string
  command?: Command
  pressed?: boolean
  disabled?: boolean
}
const tools = computed<Tool[]>(() => {
  const s = state.value
  const code = inCode(s)
  const list = currentList(s)
  const mark = (icon: IconName, label: string, type: keyof typeof m) => ({ icon, label, command: toggleMark(m[type]!), pressed: hasMark(s, m[type]!), disabled: code })
  const kind = (icon: IconName, label: string, type: keyof typeof n) => ({ icon, label, command: toggleList(n[type]!), pressed: list === n[type], disabled: code && !list })
  return [
    mark('bold', t('editor.bold'), 'strong'),
    mark('italic', t('editor.italic'), 'em'),
    mark('strike', t('editor.strike'), 'strike'),
    mark('code', t('editor.code'), 'code'),
    { icon: 'link', label: t('editor.link'), pressed: !!currentLink(s), disabled: code },
    kind('bullets', t('editor.bullets'), 'bulletList'),
    kind('numbers', t('editor.numbers'), 'orderedList'),
    kind('tasks', t('editor.tasks'), 'taskList'),
    { icon: 'outdent', label: t('editor.outdent'), command: outdent, disabled: !outdent(s) },
    { icon: 'indent', label: t('editor.indent'), command: indent, disabled: !indent(s) },
    { icon: 'quote', label: t('editor.quote'), command: toggleQuote, pressed: !!around(s, n.blockquote!) },
    { icon: 'rule', label: t('editor.rule'), command: addRule, disabled: !addRule(s) },
    { icon: 'undo', label: t('editor.undo'), command: undo, disabled: !undo(s) },
    { icon: 'redo', label: t('editor.redo'), command: redo, disabled: !redo(s) },
  ]
})

const style = computed({ get: () => currentStyle(state.value), set: (value) => run(setStyle(value)) })
const styles = computed(() => [
  { value: 'text', label: t('editor.text') },
  ...[1, 2, 3, 4, 5, 6].filter((level) => level < 5 || style.value === String(level)).map((level) => ({ value: String(level), label: t('editor.heading', { level }) })),
  { value: 'code', label: t('editor.codeBlock') },
])

const { current, stop, move } = useToolbar(tools)

const linking = ref(false)
const address = ref('')
const addressError = ref('')
const linkRow = useTemplateRef<HTMLElement>('linkRow')
function use(tool: Tool, index: number) {
  current.value = index
  if (tool.command) return run(tool.command)
  address.value = currentLink(state.value)?.href ?? ''
  addressError.value = ''
  linking.value = !linking.value
}
watch(linkRow, (row) => row?.querySelector('input')?.focus())
function closeLink() {
  linking.value = false
  view?.focus()
}
function applyLink(href = asAddress(address.value)) {
  if (!href) {
    addressError.value = t('editor.linkWrong')
    return
  }
  linking.value = false
  run(setLink(href))
}
function removeLink() {
  linking.value = false
  run(setLink(null))
}
</script>

<template>
  <div class="rounded border bg-bg focus-within:outline-3 focus-within:outline-offset-2 focus-within:outline-focus" :class="field?.invalid.value ? 'border-accent' : 'border-rule'">
    <!-- Stays in sight while a long text scrolls. In a low window it would cover the text. -->
    <div class="top-0 z-1 rounded-t border-b border-hair bg-bg [@media(height>=40rem)]:sticky">
      <FormRow toolbar class="p-1">
        <FormField class="w-36" :label="t('editor.style')"><SelectInput v-model="style" :options="styles" /></FormField>
        <FormActions>
          <div role="toolbar" :aria-label="t('editor.tools')" class="flex flex-wrap" @keydown="move">
            <IconButton
              v-for="(tool, i) in tools"
              :key="tool.icon"
              :icon="tool.icon"
              :label="tool.label"
              :aria-pressed="tool.pressed"
              :disabled="tool.disabled"
              :tabindex="i === stop ? 0 : -1"
              @mousedown.prevent
              @click="use(tool, i)"
            />
          </div>
        </FormActions>
      </FormRow>
      <div v-if="linking" ref="linkRow" class="border-t border-hair px-3 pt-2" @keydown.esc.stop.prevent="closeLink" @keydown.enter="($event.target as HTMLElement).tagName === 'INPUT' && ($event.preventDefault(), applyLink())">
        <FormRow>
          <FormField :label="t('editor.linkAddress')" :error="addressError"><TextInput v-model="address" dir="ltr" autocomplete="off" inputmode="url" /></FormField>
          <FormActions>
            <AppButton @click="applyLink()">{{ t('editor.linkSet') }}</AppButton>
            <AppButton v-if="currentLink(state)" @click="removeLink">{{ t('editor.linkRemove') }}</AppButton>
            <AppButton v-else @click="closeLink">{{ t('action.cancel') }}</AppButton>
          </FormActions>
        </FormRow>
      </div>
    </div>
    <div ref="page" />
    <div role="alert"><p v-if="problem" class="px-3 pb-2 text-sm font-bold text-accent">{{ problem }}</p></div>
  </div>
</template>
