<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { focusError } from '../app/focus'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import FormField from '../ui/FormField.vue'
import TextInput from '../ui/TextInput.vue'

// Creates a group, or renames `group`.
const props = defineProps<{ group?: Schemas['Group'] }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ saved: [group: Schemas['Group']] }>()
const { t } = useI18n()
const id = useId()
const name = ref('')
const taken = ref<string>()
const tried = ref(false)
const busy = ref(false)
const failed = ref(false)
watch(open, (shown) => {
  if (!shown) return
  name.value = props.group?.name ?? ''
  taken.value = undefined
  tried.value = failed.value = false
})
const error = computed(() => (tried.value && !name.value.trim() ? t('space.nameMissing') : name.value === taken.value ? t('group.nameTaken') : ''))
const send = () => props.group
  ? api.PUT('/api/sophidora/1/groups/{id}', { params: { path: { id: props.group.id } }, body: { name: name.value } })
  : api.POST('/api/sophidora/1/groups', { body: { name: name.value } })
async function save() {
  tried.value = true
  if (busy.value) return
  if (error.value) return focusError(`#${id}`)
  busy.value = true
  failed.value = false
  const { data, error: problem } = await send().catch(() => ({ data: undefined, error: undefined }))
  busy.value = false
  if (data) {
    open.value = false
    emit('saved', data)
  } else if (problem?.error.fields?.name) {
    taken.value = name.value
    await focusError(`#${id}`)
  } else failed.value = true
}
</script>

<template>
  <AppDialog v-model:open="open" :title="t(group ? 'group.rename' : 'groups.create')" :dirty="name !== (group?.name ?? '')">
    <form :id="id" novalidate @submit.prevent="save">
      <FormField :label="t('space.name')" :error="error"><TextInput v-model="name" maxlength="200" dir="auto" autocomplete="off" /></FormField>
      <div role="alert"><p v-if="failed" class="font-bold text-accent">{{ t('error.connection') }}</p></div>
    </form>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton type="submit" :form="id" variant="primary" :aria-busy="busy">{{ t(busy ? 'state.loading' : group ? 'action.save' : 'action.create') }}</AppButton>
    </template>
  </AppDialog>
</template>
