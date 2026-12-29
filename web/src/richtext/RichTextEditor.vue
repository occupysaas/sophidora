<script setup lang="ts">
import { toggleMark } from 'prosemirror-commands'
import type { Node as EditorNode } from 'prosemirror-model'
import { EditorState, NodeSelection, type Command } from 'prosemirror-state'
import { isInTable } from 'prosemirror-tables'
import { EditorView, type NodeView } from 'prosemirror-view'
import { computed, h, inject, onBeforeUnmount, onMounted, provide, ref, render, shallowRef, useTemplateRef, watch, type VNodeChild } from 'vue'
import { useI18n } from 'vue-i18n'
import { freeName, sizeText, upload } from '../files/files'
import { useGidoraStatus } from '../gidora/gidora'
import { drawing } from '../pages/DocumentView'
import { pageLink, pages, withoutSite, type PageName } from '../links/links'
import { useSessionStore } from '../stores/session'
import type { IconName } from '../ui/AppIcon.vue'
import AppButton from '../ui/AppButton.vue'
import ChoiceMenu from '../ui/ChoiceMenu.vue'
import { fieldKey } from '../ui/field'
import FormActions from '../ui/FormActions.vue'
import FormField from '../ui/FormField.vue'
import FormRow from '../ui/FormRow.vue'
import IconButton from '../ui/IconButton.vue'
import SearchInput from '../ui/SearchInput.vue'
import SelectInput from '../ui/SelectInput.vue'
import TextInput from '../ui/TextInput.vue'
import { addFile, addRule, around, asAddress, currentLink, currentList, currentStyle, hasMark, inCode, indent, outdent, plugins, redo, setLink, setStyle, toggleList, toggleQuote, undo } from './commands'
import type { Doc, Node } from './doc'
import { fromEditor, schema, toEditor } from './schema'
import { asked, complete, linkTo, startMention } from './suggest'
import SuggestList from './SuggestList.vue'
import { isPanel, panelNames, setting, type Panel } from './blocks/blocks'
import BlockTools from './blocks/BlockTools.vue'
import { addColumns, addFrame, addGidoraIssues, addMacro, addStatus } from './blocks/commands'
import GidoraBlockDialog from './blocks/GidoraBlockDialog.vue'
import { addTable } from './tables/commands'
import TableTools from './tables/TableTools.vue'
import { tableView } from './tables/view'
import { useToolbar } from './toolbar'

// Edits the text of a page, inside a FormField. Adapted from Gidora. It takes the
// document once, when it appears, and only one that `toEditor` can take. `read`
// gives what it is now: making that at each key would be slow on a long page.
const props = defineProps<{ document: Doc; page: string; busy?: boolean; noFiles?: boolean }>()
const emit = defineEmits<{ change: []; uploading: [value: boolean] }>()
const { t, locale } = useI18n()
const session = useSessionStore()
const gidora = useGidoraStatus()
const gidoraDialog = ref(false)
const field = inject(fieldKey)
provide(fieldKey, undefined) // the field's label is for the text, not for the tools
const page = useTemplateRef<HTMLElement>('page')
const { nodes: n, marks: m } = schema
const start = toEditor(props.document)!
const state = shallowRef(EditorState.create({ doc: start.doc, plugins }))
let view: EditorView | undefined
defineExpose({ read: () => fromEditor(state.value.doc, start.added), focus: () => view?.focus(), uploaded: () => uploads })

const { block, piece } = drawing(t, props.page, { editing: true })
/** What the editor can't change looks as it does on the page. */
const placeholder = (tag: string, draw: (node: Node) => VNodeChild) => (node: EditorNode): NodeView => {
  const dom = document.createElement(tag)
  render(h(tag, [draw(node.attrs.json as Node)]), dom)
  return { dom, ignoreMutation: () => true, destroy: () => render(null, dom) }
}
function macro(node: EditorNode): NodeView {
  const dom = document.createElement('div')
  const contentDOM = document.createElement('div')
  const { extra } = node.attrs
  const name = String(extra?.name ?? '')
  if (name === 'section' || name === 'column') {
    if (name === 'section') contentDOM.className = 'page-columns'
    dom.append(contentDOM)
    return { dom, contentDOM }
  }
  const [panel, expand, title] = [isPanel(name) ? name : undefined, name === 'expand', setting(extra, 'title')]
  dom.className = panel ? `page-panel page-panel-${panel}` : expand ? 'page-expand' : 'page-macro'
  const heading = Object.assign(document.createElement('p'), {
    className: panel ? 'page-panel-title' : expand ? 'page-expand-title' : 'page-macro-name',
    contentEditable: 'false',
    dir: panel || expand ? 'auto' : 'ltr',
    textContent: panel ? title || t(panelNames[panel]) : expand ? title || setting(extra, '') || t('blocks.more') : name,
  })
  dom.append(heading, contentDOM)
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
    nodeViews: { table: tableView, macro, taskItem, unknownInline: placeholder('span', piece), unknownBlock: placeholder('div', block) },
    editable: () => !props.busy,
    attributes: () => ({
      class: 'page-text',
      role: 'textbox',
      'aria-multiline': 'true',
      ...(field && { id: field.id, 'aria-label': field.label.value, 'aria-invalid': String(field.invalid.value) }),
      ...(suggesting.value && active.value && { 'aria-autocomplete': 'list', 'aria-activedescendant': active.value }),
      ...(field?.describedBy.value && { 'aria-describedby': field.describedBy.value }),
    }),
    dispatchTransaction(tr) {
      state.value = state.value.apply(tr)
      for (const file of coming) file.at = tr.mapping.map(file.at)
      view!.updateState(state.value)
      if (!tr.docChanged) return
      problem.value = ''
      emit('change')
    },
    handleKeyDown(_view, event) {
      if (!suggesting.value) return false
      if (event.key !== 'Escape') return suggestions.value?.keys(event) ?? false
      // Closes only the list, and not the dialog that the editor is in.
      event.stopPropagation()
      dismissed.value = suggesting.value.from
      return true
    },
    transformPastedHTML: clean,
    transformPastedText: clean,
    handleDOMEvents: {
      // Otherwise the browser would leave the page and open the file.
      drop(_view, event) {
        if (!event.dataTransfer?.files.length || view!.dragging) return false
        event.preventDefault()
        addFiles([...event.dataTransfer.files], view!.posAtCoords({ left: event.clientX, top: event.clientY })?.pos)
        return true
      },
    },
    handlePaste(_view, event) {
      const text = event.clipboardData?.getData('text/plain').trim() ?? ''
      // Text from a spreadsheet comes with a picture of itself.
      if (!text && event.clipboardData?.files.length) {
        addFiles([...event.clipboardData.files], undefined, true)
        return true
      }
      // Pasting only an address makes a link, of the selected text if there is any.
      return /^https?:\/\/\S+$/.test(text) && !inCode(state.value) && run(setLink(withoutSite(text)))
    },
  })
})
onBeforeUnmount(() => view?.destroy())
watch(() => [field?.label.value, field?.invalid.value, field?.describedBy.value, props.busy], () => view?.setProps({}))

// Files go to the page at once. Their place in the text moves with what is typed.
const coming = new Set<{ name: string; at: number }>()
const adding = ref('')
let uploads = Promise.resolve()
function addFiles(files: File[], at = state.value.selection.to, pasted = false) {
  problem.value = ''
  if (props.noFiles) problem.value = t('files.notAllowed')
  else if (!session.fileLimit) problem.value = t('files.off')
  else for (const file of files) {
    // Every pasted picture has the same name.
    const name = pasted && file.name === 'image.png' ? `${new Date().toLocaleString('sv').replaceAll(':', '.')}.png` : file.name
    if (file.size > session.fileLimit) {
      problem.value = t('files.tooLarge', { name, size: sizeText(session.fileLimit, locale.value) })
      continue
    }
    const place = { name, at }
    coming.add(place)
    emit('uploading', true)
    uploads = uploads.then(async () => {
      adding.value = name
      const added = await freeName(props.page, name).then((free) => upload(props.page, file, free)).catch(() => undefined)
      coming.delete(place)
      if (!coming.size) {
        adding.value = ''
        emit('uploading', false)
      }
      if (!view || view.isDestroyed) return
      if (added) view.dispatch(addFile(view.state, place.at, added.title, added.mediaType))
      else problem.value = t('files.failed', { name })
    })
  }
}
const chooser = useTemplateRef<HTMLInputElement>('chooser')
function chosen() {
  addFiles([...chooser.value!.files ?? []])
  chooser.value!.value = '' // or choosing the same one again would do nothing
  view?.focus()
}
/** The picture that is selected. */
const picture = computed(() => {
  const { selection } = state.value
  const json = selection instanceof NodeSelection ? (selection.node.attrs.json as Node | undefined) : undefined
  return json?.type === 'image' ? { json, at: selection.from } : undefined
})
const about = ref('')
watch(() => picture.value?.json, (json) => (about.value = String(json?.attrs?.alt ?? '')))
function describe() {
  const { json, at } = picture.value!
  const { alt: _, ...attrs } = json.attrs!
  const tr = state.value.tr.setNodeAttribute(at, 'json', { ...json, attrs: { ...attrs, ...(about.value.trim() && { alt: about.value.trim() }) } })
  view!.dispatch(tr.setSelection(NodeSelection.create(tr.doc, at)))
  view!.focus()
}

// Choosing a page or person while typing.
const suggestions = useTemplateRef('suggestions')
const active = ref<string>()
/** Where someone closed the list. */
const dismissed = ref<number>()
const focused = ref(false)
const suggesting = computed(() => {
  const found = focused.value ? asked(state.value) : undefined
  return found && found.from !== dismissed.value ? found : undefined
})
watch(() => asked(state.value)?.from, (from) => from === undefined && (dismissed.value = undefined))
watch(active, () => view?.setProps({}))
const placeOf = () => view!.coordsAtPos(Math.min(suggesting.value?.from ?? 0, state.value.doc.content.size))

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
    { icon: 'picture', label: t('editor.picture'), disabled: code || props.noFiles || !session.fileLimit },
    kind('bullets', t('editor.bullets'), 'bulletList'),
    kind('numbers', t('editor.numbers'), 'orderedList'),
    kind('tasks', t('editor.tasks'), 'taskList'),
    { icon: 'outdent', label: t('editor.outdent'), command: outdent, disabled: !outdent(s) },
    { icon: 'indent', label: t('editor.indent'), command: indent, disabled: !indent(s) },
    { icon: 'quote', label: t('editor.quote'), command: toggleQuote, pressed: !!around(s, n.blockquote!) },
    { icon: 'table', label: t('table.add'), command: addTable, disabled: !addTable(s) },
    { icon: 'rule', label: t('editor.rule'), command: addRule, disabled: !addRule(s) },
    { icon: 'undo', label: t('editor.undo'), command: undo, disabled: !undo(s) },
    { icon: 'redo', label: t('editor.redo'), command: redo, disabled: !redo(s) },
  ]
})

type Block = Panel | 'mention' | 'expand' | 'status' | 'columns' | 'toc' | 'children' | 'gidora'
const blocks: Record<Exclude<Block, 'gidora'>, Command> = {
  mention: startMention,
  info: addFrame('info'), tip: addFrame('tip'), note: addFrame('note'), warning: addFrame('warning'), panel: addFrame('panel'), expand: addFrame('expand'),
  status: (s, dispatch) => addStatus(t('blocks.status'))(s, dispatch), columns: addColumns, toc: addMacro('toc'), children: addMacro('children'),
}
function chooseBlock(value: Block) {
  if (value === 'gidora') {
    gidoraDialog.value = true
    return
  }
  run(blocks[value])
}
function insertGidoraBlock(jql: string, maxIssues: number) {
  run(addGidoraIssues(jql, maxIssues))
}
/** Comments have only those that make sense in one. */
const blockOptions = computed(() => ([
  { value: 'mention', label: t('links.mention') },
  { value: 'info', label: t('blocks.info') },
  { value: 'tip', label: t('blocks.tip') },
  { value: 'note', label: t('blocks.note') },
  { value: 'warning', label: t('blocks.warning') },
  { value: 'panel', label: t('blocks.panel') },
  { value: 'expand', label: t('blocks.expand') },
  { value: 'status', label: t('blocks.status') },
  { value: 'columns', label: t('blocks.columns') },
  { value: 'toc', label: t('blocks.toc') },
  { value: 'children', label: t('blocks.children') },
  ...(gidora.value?.enabled ? [{ value: 'gidora' as const, label: t('gidora.issuesBlock') }] : []),
] satisfies { value: Block; label: string }[]).filter(({ value }) => {
  if (props.noFiles && ['columns', 'toc', 'children', 'gidora'].includes(value)) return false
  if (value === 'gidora') return addGidoraIssues('x', 20)(state.value)
  return blocks[value](state.value)
}))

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
const linked = ref('')
let found: PageName[] = []
const searchPages = pages((all) => (found = all))
function linkPage() {
  const page = found.find((p) => p.id === linked.value)
  if (!page) return
  linking.value = false
  run(linkTo(pageLink(page)))
}
const linkRow = useTemplateRef<HTMLElement>('linkRow')
function use(tool: Tool, index: number) {
  current.value = index
  if (tool.command) return run(tool.command)
  if (tool.icon === 'picture') return chooser.value!.click()
  address.value = currentLink(state.value)?.href ?? ''
  linked.value = ''
  addressError.value = ''
  linking.value = !linking.value
}
watch(linkRow, (row) => row?.querySelector('input')?.focus())
function closeLink() {
  linking.value = false
  view?.focus()
}
function applyLink(href = asAddress(withoutSite(address.value.trim()))) {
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
          <ChoiceMenu v-if="blockOptions.length" start icon="plus" :label="t('blocks.add')" :options="blockOptions" @choose="chooseBlock" />
          <div role="toolbar" :aria-label="t('editor.tools')" class="flex min-w-0 flex-1 flex-wrap" @keydown="move">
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
      <TableTools v-if="isInTable(state)" :state="state" @run="run" @close="view?.focus()" />
      <BlockTools :state="state" @run="run" @close="view?.focus()" />
      <div v-if="linking" ref="linkRow" class="border-t border-hair px-3 pt-2" @keydown.esc.stop.prevent="closeLink" @keydown.enter="!$event.defaultPrevented && ($event.target as HTMLElement).tagName === 'INPUT' && ($event.preventDefault(), applyLink())">
        <FormRow>
          <FormField :label="t('links.page')"><SearchInput v-model="linked" :search="searchPages" @choose="linkPage" /></FormField>
          <FormField :label="t('links.orAddress')" :error="addressError"><TextInput v-model="address" dir="ltr" autocomplete="off" inputmode="url" /></FormField>
          <FormActions>
            <AppButton @click="applyLink()">{{ t('editor.linkSet') }}</AppButton>
            <AppButton v-if="currentLink(state)" @click="removeLink">{{ t('editor.linkRemove') }}</AppButton>
            <AppButton v-else @click="closeLink">{{ t('action.cancel') }}</AppButton>
          </FormActions>
        </FormRow>
      </div>
      <div v-if="picture" class="border-t border-hair px-3 pt-2" @keydown.enter="($event.target as HTMLElement).tagName === 'INPUT' && ($event.preventDefault(), describe())">
        <FormRow>
          <FormField :label="t('editor.pictureText')" :hint="t('editor.pictureHint')"><TextInput v-model="about" maxlength="500" dir="auto" autocomplete="off" /></FormField>
          <FormActions><AppButton @click="describe">{{ t('editor.pictureSet') }}</AppButton></FormActions>
        </FormRow>
      </div>
    </div>
    <input ref="chooser" type="file" multiple class="hidden" :aria-label="t('editor.picture')" @change="chosen" />
    <div ref="page" @focusin="focused = true" @focusout="focused = false" />
    <SuggestList v-if="suggesting" ref="suggestions" :asked="suggesting" :at="placeOf" @choose="run(complete(suggesting, $event))" @active="active = $event" />
    <GidoraBlockDialog v-model:open="gidoraDialog" @save="insertGidoraBlock" />
    <p role="status" class="px-3 text-sm text-muted wrap-anywhere">{{ adding && t('files.adding', { name: adding }) }}</p>
    <div role="alert"><p v-if="problem" class="px-3 pb-2 text-sm font-bold text-accent">{{ problem }}</p></div>
  </div>
</template>
