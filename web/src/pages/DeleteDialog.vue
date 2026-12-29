<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import CheckBox from '../ui/CheckBox.vue'

// Moves a page to the trash or the archive.
const props = defineProps<{ page: Schemas['Page']; to: Schemas['PageRemoval']['to'] }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ deleted: [] }>()
const { t } = useI18n()
const below = ref(false)
const busy = ref(false)
const problem = ref('')
watch(open, () => {
  below.value = false
  problem.value = ''
})
async function remove() {
  if (busy.value) return
  busy.value = true
  const { response } = await api.POST('/api/sophidora/1/pages/{id}/remove', { params: { path: { id: props.page.id } }, body: { to: props.to, below: below.value } }).catch(() => ({ response: undefined }))
  busy.value = false
  // 400 without those below: they are only hidden by this one. With them: one is the home page.
  problem.value = response?.ok ? '' : t(response?.status === 400 ? (below.value ? 'removed.homeBelow' : 'restrict.deleteRefused') : response?.status === 403 ? 'removed.refused' : 'error.connection')
  if (problem.value) return
  open.value = false
  emit('deleted')
}
</script>

<template>
  <AppDialog v-model:open="open" :title="t(to === 'trashed' ? 'page.deleteQuestion' : 'removed.archiveQuestion')">
    <p class="mb-2 font-bold wrap-anywhere"><bdi>{{ page.title }}</bdi></p>
    <p>{{ t(to === 'trashed' ? 'page.deleteText' : 'removed.archiveText') }}</p>
    <CheckBox v-model="below" :label="t('removed.withBelow')" :hint="t('removed.withBelowHint')" class="mt-2" />
    <div role="alert"><p v-if="problem" class="mt-2 font-bold text-accent">{{ problem }}</p></div>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton :variant="to === 'trashed' ? 'danger' : 'primary'" :aria-busy="busy" @click="remove">{{ t(busy ? 'state.loading' : to === 'trashed' ? 'page.delete' : 'removed.archive') }}</AppButton>
    </template>
  </AppDialog>
</template>
