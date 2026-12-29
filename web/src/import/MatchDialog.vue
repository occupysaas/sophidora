<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { focusError } from '../app/focus'
import { people } from '../app/people'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import FormField from '../ui/FormField.vue'
import SearchInput from '../ui/SearchInput.vue'

// Chooses the account of someone from an import.
const props = defineProps<{ person: Schemas['ImportedPerson'] }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ saved: [] }>()
const { t } = useI18n()
const id = useId()
const account = ref('')
const tried = ref(false)
const busy = ref(false)
const failed = ref(false)
const suggested = computed(() => (props.person.sameEmail ? [{ value: props.person.sameEmail.id, label: props.person.sameEmail.name }] : []))
watch(open, (shown) => {
  if (!shown) return
  account.value = props.person.sameEmail?.id ?? ''
  tried.value = failed.value = false
}, { immediate: true })
const error = computed(() => (tried.value && !account.value ? t('imported.missing') : ''))

async function save() {
  tried.value = true
  if (busy.value) return
  if (error.value) return focusError(`#${id}`)
  busy.value = true
  failed.value = false
  const { response } = await api.PUT('/api/sophidora/1/imported-people/{person}', { params: { path: { person: props.person.id } }, body: { accountId: account.value } }).catch(() => ({ response: undefined }))
  busy.value = false
  failed.value = !response?.ok
  if (failed.value) return
  open.value = false
  emit('saved')
}
</script>

<template>
  <AppDialog v-model:open="open" :title="t('imported.choose')" :dirty="account !== (person.sameEmail?.id ?? '')">
    <form :id="id" novalidate @submit.prevent="save">
      <p class="font-bold wrap-anywhere"><bdi>{{ person.name }}</bdi></p>
      <p class="mb-4 wrap-anywhere text-muted"><bdi>{{ person.email }}</bdi></p>
      <FormField :label="t('imported.account')" :error="error"><SearchInput v-model="account" :options="suggested" :search="people" people /></FormField>
      <p>{{ t('imported.gets') }} <strong>{{ t('imported.final') }}</strong></p>
      <div role="alert"><p v-if="failed" class="mt-2 font-bold text-accent">{{ t('error.connection') }}</p></div>
    </form>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton type="submit" :form="id" variant="primary" :aria-busy="busy">{{ t(busy ? 'state.loading' : 'imported.match') }}</AppButton>
    </template>
  </AppDialog>
</template>
