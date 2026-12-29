<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { focusError } from '../app/focus'
import { people } from '../app/people'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import CheckBox from '../ui/CheckBox.vue'
import FormField from '../ui/FormField.vue'
import SearchInput from '../ui/SearchInput.vue'
import TextArea from '../ui/TextArea.vue'
import TextInput from '../ui/TextInput.vue'
import { suggestKey, validKey } from './key'

// Creates a space, or changes `space`. `owner` is the name of its owner.
const props = defineProps<{ space?: Schemas['Space']; owner?: string }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ saved: [space: Schemas['Space']] }>()
const { t } = useI18n()

const start = () => ({
  name: props.space?.name ?? '',
  key: '',
  description: props.space?.description.plain?.value ?? '',
  owner: props.space?.spaceOwnerId ?? '',
  alone: false,
})
const form = ref(start())
const before = ref(start())
const typedKey = ref(false)
const tried = ref(false)
const busy = ref(false)
const failed = ref(false)
/** The key that another space turned out to have. */
const taken = ref('')
watch(open, (shown) => {
  if (!shown) return
  form.value = start()
  before.value = start()
  typedKey.value = tried.value = failed.value = false
  taken.value = ''
}, { immediate: true })
watch(() => form.value.name, (name) => {
  if (!props.space && !typedKey.value) form.value.key = suggestKey(name)
})

const dirty = computed(() => JSON.stringify(form.value) !== JSON.stringify(before.value))
const nameError = computed(() => (tried.value && !form.value.name.trim() ? t('space.nameMissing') : ''))
const keyError = computed(() => {
  if (props.space || !tried.value) return ''
  if (!validKey(form.value.key)) return t('space.keyWrong')
  return form.value.key === taken.value ? t('space.keyTaken') : ''
})
const owners = computed(() => (props.space ? [{ value: props.space.spaceOwnerId, label: props.owner ?? '' }] : []))

function send() {
  const { name, key, description, owner, alone } = form.value
  if (!props.space) return api.POST('/wiki/api/v2/spaces', { body: { key, name, description: { representation: 'plain', value: description }, createPrivateSpace: alone } })
  return api.PUT('/api/sophidora/1/spaces/{id}', {
    params: { path: { id: props.space.id } },
    // Only what changed, so that nobody else's change is undone.
    body: { ...(name !== before.value.name && { name }), ...(description !== before.value.description && { description }), ...(owner !== before.value.owner && { spaceOwnerId: owner }) },
  })
}
async function save() {
  tried.value = true
  if (busy.value) return
  if (nameError.value || keyError.value) return focusError('#space-form')
  busy.value = true
  failed.value = false
  const { data, error } = await send().catch(() => ({ data: undefined, error: undefined }))
  busy.value = false
  if (data) {
    open.value = false
    emit('saved', data)
  } else if (error?.error.fields?.key) {
    taken.value = form.value.key
    await focusError('#space-form')
  } else failed.value = true
}
</script>

<template>
  <AppDialog v-model:open="open" :title="t(space ? 'space.edit' : 'spaces.create')" :dirty="dirty">
    <!-- The dialog checks the fields itself, so messages are in the chosen language. -->
    <form id="space-form" novalidate @submit.prevent="save">
      <FormField :label="t('space.name')" :error="nameError"><TextInput v-model="form.name" maxlength="200" dir="auto" autocomplete="off" /></FormField>
      <FormField v-if="!space" :label="t('space.key')" :hint="t('space.keyHint')" :error="keyError">
        <TextInput v-model="form.key" maxlength="255" dir="ltr" autocomplete="off" autocapitalize="characters" spellcheck="false" @input="typedKey = true" />
      </FormField>
      <FormField :label="t('space.description')"><TextArea v-model="form.description" maxlength="5000" /></FormField>
      <FormField v-if="space" :label="t('space.owner')"><SearchInput v-model="form.owner" :options="owners" :search="people" people /></FormField>
      <CheckBox v-if="!space" v-model="form.alone" :label="t('space.private')" :hint="t('space.privateHint')" />
      <div role="alert"><p v-if="failed" class="font-bold text-accent">{{ t('error.connection') }}</p></div>
    </form>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton type="submit" form="space-form" variant="primary" :aria-busy="busy">{{ t(busy ? 'state.loading' : space ? 'action.save' : 'action.create') }}</AppButton>
    </template>
  </AppDialog>
</template>
