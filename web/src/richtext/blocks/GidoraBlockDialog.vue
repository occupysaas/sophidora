<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AppButton from '../../ui/AppButton.vue'
import AppDialog from '../../ui/AppDialog.vue'
import FormField from '../../ui/FormField.vue'
import TextInput from '../../ui/TextInput.vue'

const props = defineProps<{ initialJql?: string; initialMax?: number; editing?: boolean }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ save: [jql: string, maxIssues: number] }>()
const { t } = useI18n()
const formId = useId()

const jql = ref('')
const maxIssues = ref('20')
const tried = ref(false)

watch(open, (isOpen) => {
  if (!isOpen) return
  jql.value = props.initialJql ?? ''
  maxIssues.value = String(props.initialMax ?? 20)
  tried.value = false
}, { immediate: true })

const jqlError = computed(() => {
  if (!tried.value) return ''
  const trimmed = jql.value.trim()
  if (!trimmed) return t('gidora.jqlRequired')
  if (trimmed.length > 1000) return t('gidora.jqlTooLong')
  return ''
})

const maxError = computed(() => {
  if (!tried.value) return ''
  const n = Number(maxIssues.value)
  if (!Number.isInteger(n) || n < 1 || n > 50) return t('gidora.maxIssuesRange')
  return ''
})

function submit() {
  tried.value = true
  if (jqlError.value || maxError.value) return
  emit('save', jql.value.trim(), Number(maxIssues.value))
  open.value = false
}
</script>

<template>
  <Teleport to="body">
    <AppDialog v-model:open="open" :title="editing ? t('gidora.editBlock') : t('gidora.addBlock')">
      <form :id="formId" class="grid gap-4" novalidate @submit.prevent="submit">
        <FormField :label="t('gidora.jql')" :hint="t('gidora.jqlHint')" :error="jqlError">
          <TextInput v-model="jql" dir="ltr" maxlength="1000" autocomplete="off" placeholder="project = DEMO ORDER BY updated DESC" />
        </FormField>
        <FormField :label="t('gidora.maxIssues')" :error="maxError">
          <TextInput v-model="maxIssues" type="number" min="1" max="50" dir="ltr" autocomplete="off" />
        </FormField>
      </form>
      <template #footer="{ close }">
        <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
        <AppButton variant="primary" type="submit" :form="formId">{{ editing ? t('blocks.apply') : t('gidora.insert') }}</AppButton>
      </template>
    </AppDialog>
  </Teleport>
</template>
