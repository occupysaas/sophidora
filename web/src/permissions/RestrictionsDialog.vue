<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { people } from '../app/people'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import FormRow from '../ui/FormRow.vue'
import IconButton from '../ui/IconButton.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import type { Choice } from '../ui/search'
import SearchInput from '../ui/SearchInput.vue'
import SelectInput from '../ui/SelectInput.vue'
import { groups } from './rights'

// Limits who may see or change a page.
type Entry = Schemas['PageRestriction']
const props = defineProps<{ page: Schemas['Page'] }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ saved: [] }>()
const { t } = useI18n()
const session = useSessionStore()
const id = useId()
const level = ref<Schemas['RestrictionLevel']>('none')
const entries = ref<Entry[]>([])
const hiddenBy = ref<Schemas['PageName'][]>([])
const before = ref('')
const state = ref<'loading' | 'failed' | 'done'>('loading')
const busy = ref(false)
const problem = ref<'yourself' | 'failed'>()
const picked = ref('')
const now = () => JSON.stringify([level.value, entries.value])
const dirty = computed(() => state.value === 'done' && now() !== before.value)

let latest = 0
async function load() {
  const mine = ++latest
  state.value = 'loading'
  problem.value = undefined
  const { data } = await api.GET('/api/sophidora/1/pages/{id}/restrictions', { params: { path: { id: props.page.id } } }).catch(() => ({ data: undefined }))
  if (mine !== latest) return
  state.value = data ? 'done' : 'failed'
  if (!data) return
  level.value = data.restriction
  entries.value = data.entries
  hiddenBy.value = data.hiddenBy
  before.value = now()
}
watch(open, (shown) => shown && load(), { immediate: true })

const levels = computed(() => [{ value: 'none', label: t('restrict.none') }, { value: 'edit', label: t('restrict.edit') }, { value: 'view', label: t('restrict.view') }])
const chosen = computed({
  get: () => level.value as string,
  set: (value) => {
    level.value = value as typeof level.value
    // Whoever limits a page usually wants to stay in.
    const me = session.user
    if (value !== 'none' && entries.value.length === 0 && me) entries.value = [{ kind: 'person', id: me.id, name: me.name, canEdit: true }]
  },
})
const access = computed(() => [{ value: 'view', label: t('restrict.canView') }, { value: 'edit', label: t('restrict.canEdit') }])
function add(kind: Entry['kind'], who: Choice) {
  picked.value = ''
  if (who.value && !entries.value.some((e) => e.kind === kind && e.id === who.value)) entries.value = [...entries.value, { kind, id: who.value, name: who.label, canEdit: level.value === 'edit' }]
}
const set = (entry: Entry, canEdit: boolean) => (entries.value = entries.value.map((e) => (e === entry ? { ...e, canEdit } : e)))
const remove = (entry: Entry) => (entries.value = entries.value.filter((e) => e !== entry))

async function save() {
  if (busy.value) return
  busy.value = true
  problem.value = undefined
  const body = { restriction: level.value, entries: level.value === 'none' ? [] : entries.value.map(({ kind, id, canEdit }) => ({ kind, id, canEdit })) }
  const { data, response } = await api.PUT('/api/sophidora/1/pages/{id}/restrictions', { params: { path: { id: props.page.id } }, body }).catch(() => ({ data: undefined, response: undefined }))
  busy.value = false
  if (!data) {
    problem.value = response?.status === 400 ? 'yourself' : 'failed'
    return
  }
  open.value = false
  emit('saved')
}
</script>

<template>
  <AppDialog v-model:open="open" wide :title="t('restrict.title')" :dirty="dirty">
    <LoadingSpinner v-if="state === 'loading'" />
    <EmptyState v-else-if="state === 'failed'" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
    <form v-else :id="id" novalidate @submit.prevent="save">
      <div v-if="hiddenBy.length" class="mb-4 rounded bg-tag px-3 py-2">
        <p>{{ t('restrict.hiddenBy') }}</p>
        <ul role="list"><li v-for="p in hiddenBy" :key="p.id" class="font-bold wrap-anywhere"><bdi>{{ p.title }}</bdi></li></ul>
      </div>
      <FormField :label="t('restrict.who')" :hint="level === 'view' ? t('restrict.viewHint') : undefined"><SelectInput v-model="chosen" :options="levels" /></FormField>
      <template v-if="level !== 'none'">
        <FormRow>
          <FormField :label="t('restrict.addPerson')"><SearchInput v-model="picked" :search="people" people @choose="add('person', $event)" /></FormField>
          <FormField :label="t('restrict.addGroup')"><SearchInput v-model="picked" :search="groups" @choose="add('group', $event)" /></FormField>
        </FormRow>
        <ul v-if="entries.length" role="list" class="divide-y divide-hair border-y border-hair">
          <li v-for="e in entries" :key="e.kind + e.id" class="flex flex-wrap items-center gap-x-4 gap-y-1 py-2">
            <p class="min-w-0 grow basis-40 wrap-anywhere"><bdi>{{ e.name }}</bdi><span v-if="e.kind === 'group'" class="ms-2 rounded bg-tag px-2 text-sm font-bold">{{ t('permission.group') }}</span></p>
            <div class="flex items-center gap-2">
              <SelectInput v-if="level === 'view'" :model-value="e.canEdit ? 'edit' : 'view'" :options="access" :aria-label="t('restrict.accessOf', { name: e.name })" @update:model-value="set(e, $event === 'edit')" />
              <IconButton icon="close" :label="t('group.remove', { name: e.name })" @click="remove(e)" />
            </div>
          </li>
        </ul>
        <p class="mt-4 text-sm text-muted">{{ t('restrict.always') }}</p>
      </template>
      <div role="alert"><p v-if="problem" class="mt-4 font-bold text-accent">{{ t(problem === 'yourself' ? 'restrict.yourself' : 'error.connection') }}</p></div>
    </form>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton v-if="state === 'done'" type="submit" :form="id" variant="primary" :aria-busy="busy">{{ t(busy ? 'state.loading' : 'action.save') }}</AppButton>
    </template>
  </AppDialog>
</template>
