<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api/client'
import { focusError } from '../app/focus'
import { people } from '../app/people'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import FormField from '../ui/FormField.vue'
import SearchInput from '../ui/SearchInput.vue'
import SelectInput from '../ui/SelectInput.vue'

// Asks who gets the spaces of an export, and starts the import.
const props = defineProps<{ file: string }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ started: [] }>()
const { t } = useI18n()
const session = useSessionStore()
const id = useId()
const owner = ref('')
const versions = ref('0')
const tried = ref(false)
const busy = ref(false)
const problem = ref('')
const me = computed(() => (session.user ? [{ value: session.user.id, label: session.user.name }] : []))
const choices = computed(() => [{ value: '0', label: t('imports.allVersions') }, { value: '10', label: t('imports.someVersions', { count: 10 }) }, { value: '1', label: t('imports.newestVersion') }])
watch(open, (shown) => {
  if (!shown) return
  owner.value = session.user?.id ?? ''
  versions.value = '0'
  tried.value = false
  problem.value = ''
}, { immediate: true })
const error = computed(() => (tried.value && !owner.value ? t('imported.missing') : ''))

async function start() {
  tried.value = true
  if (busy.value) return
  if (error.value) return focusError(`#${id}`)
  busy.value = true
  const { response } = await api.POST('/api/sophidora/1/imports', { body: { file: props.file, importing: true, ownerId: owner.value, versions: Number(versions.value) } }).catch(() => ({ response: undefined }))
  busy.value = false
  problem.value = response?.ok ? '' : t(response?.status === 409 ? 'imports.busy' : response?.status === 404 ? 'imports.gone' : 'error.connection')
  if (problem.value) return
  open.value = false
  emit('started')
}
</script>

<template>
  <AppDialog v-model:open="open" :title="t('imports.start')" :dirty="owner !== session.user?.id || versions !== '0'">
    <form :id="id" novalidate @submit.prevent="start">
      <p class="mb-4 font-bold wrap-anywhere"><bdi>{{ file }}</bdi></p>
      <FormField :label="t('imports.owner')" :hint="t('imports.ownerHint')" :error="error"><SearchInput v-model="owner" :options="me" :search="people" people /></FormField>
      <FormField :label="t('imports.versions')"><SelectInput v-model="versions" :options="choices" /></FormField>
      <p>{{ t('imports.startText') }}</p>
      <div role="alert"><p v-if="problem" class="mt-2 font-bold text-accent">{{ problem }}</p></div>
    </form>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton type="submit" :form="id" variant="primary" :aria-busy="busy">{{ t(busy ? 'state.loading' : 'imports.import') }}</AppButton>
    </template>
  </AppDialog>
</template>
