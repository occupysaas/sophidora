<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { focusError } from '../app/focus'
import { people } from '../app/people'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import CheckBox from '../ui/CheckBox.vue'
import FormField from '../ui/FormField.vue'
import SearchInput from '../ui/SearchInput.vue'
import SelectInput from '../ui/SelectInput.vue'
import { effective, groups, rights, type Right } from './rights'

// Sets what one person, one group or everyone may do in a space. Without `entry`
// one chooses who. `listed` are those that are shown already.
type Entry = Schemas['SpacePermission']
const props = defineProps<{ space: string; entry?: Entry; listed: readonly Entry[] }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ saved: [] }>()
const { t } = useI18n()
const id = useId()

const start = () => ({ kind: props.entry?.kind ?? 'person', id: props.entry?.id ?? '', allows: props.entry?.allows ?? (['view'] as Right[]) })
const form = ref(start())
const before = ref('')
const tried = ref(false)
const busy = ref(false)
const failed = ref(false)
watch(open, (shown) => {
  if (!shown) return
  form.value = start()
  before.value = JSON.stringify(form.value)
  tried.value = failed.value = false
}, { immediate: true })
const dirty = computed(() => JSON.stringify(form.value) !== before.value)
const kinds = computed(() => [{ value: 'person', label: t('permission.person') }, { value: 'group', label: t('permission.group') }, { value: 'everyone', label: t('permission.everyone') }])
const kind = computed({
  get: () => form.value.kind,
  set: (value: string) => {
    form.value.kind = value as Entry['kind']
    form.value.id = ''
  },
})
const missing = computed(() => (tried.value && form.value.kind !== 'everyone' && !form.value.id ? t('picker.choose') : ''))
// Someone who is in the list already starts with what they have, so that it isn't lost.
watch(() => [form.value.kind, form.value.id], () => {
  const found = !props.entry && props.listed.find((e) => e.kind === form.value.kind && (e.id ?? '') === form.value.id)
  if (found) form.value.allows = found.allows
})

const has = computed(() => effective(form.value.allows))
function set(right: Right, on: boolean) {
  form.value.allows = on ? [...form.value.allows, right] : form.value.allows.filter((r) => r !== right)
}
async function save(allows: readonly Right[]) {
  tried.value = true
  if (busy.value) return
  if (missing.value) return focusError(`#${id}`)
  busy.value = true
  failed.value = false
  const { kind, id: who } = form.value
  const { response } = await api.PUT('/api/sophidora/1/spaces/{id}/permissions', { params: { path: { id: props.space } }, body: { kind, ...(who && { id: who }), allows: [...allows] } }).catch(() => ({ response: undefined }))
  busy.value = false
  failed.value = !response?.ok
  if (failed.value) return
  open.value = false
  emit('saved')
}
</script>

<template>
  <AppDialog v-model:open="open" :title="t(entry ? 'permission.edit' : 'permission.add')" :dirty="dirty">
    <form :id="id" novalidate @submit.prevent="save(has)">
      <p v-if="entry" class="mb-4 font-bold wrap-anywhere"><bdi>{{ entry.kind === 'everyone' ? t('permission.everyone') : entry.name }}</bdi></p>
      <template v-else>
        <FormField :label="t('permission.for')"><SelectInput v-model="kind" :options="kinds" /></FormField>
        <FormField v-if="kind === 'person'" key="person" :label="t('permission.person')" :error="missing"><SearchInput v-model="form.id" :search="people" people /></FormField>
        <FormField v-else-if="kind === 'group'" key="group" :label="t('permission.group')" :error="missing"><SearchInput v-model="form.id" :search="groups" /></FormField>
      </template>
      <fieldset>
        <legend class="font-bold">{{ t('permission.allows') }}</legend>
        <!-- What comes with another right is ticked, and can't be taken away by itself. -->
        <CheckBox v-for="r in rights" :key="r.right" :label="t(r.label)" :hint="r.right === 'administer' ? t('permission.administerHint') : undefined"
          :model-value="has.includes(r.right)" :disabled="r.right === 'view' || (r.right !== 'administer' && form.allows.includes('administer'))" @update:model-value="set(r.right, $event)" />
      </fieldset>
      <div role="alert"><p v-if="failed" class="mt-2 font-bold text-accent">{{ t('error.connection') }}</p></div>
    </form>
    <template #footer="{ close }">
      <AppButton v-if="entry" variant="danger" class="me-auto" :aria-busy="busy" @click="save([])">{{ t('action.remove') }}</AppButton>
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton type="submit" :form="id" variant="primary" :aria-busy="busy">{{ t(busy ? 'state.loading' : 'action.save') }}</AppButton>
    </template>
  </AppDialog>
</template>
