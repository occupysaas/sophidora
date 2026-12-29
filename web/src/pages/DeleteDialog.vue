<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'

const props = defineProps<{ page: Schemas['Page'] }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ deleted: [] }>()
const { t } = useI18n()
const busy = ref(false)
const failed = ref(false)
/** Pages below it are only hidden by this one. */
const refused = ref(false)
watch(open, () => (failed.value = refused.value = false))
async function remove() {
  if (busy.value) return
  busy.value = true
  const { response } = await api.DELETE('/wiki/api/v2/pages/{id}', { params: { path: { id: props.page.id } } }).catch(() => ({ response: undefined }))
  busy.value = false
  failed.value = !response?.ok
  refused.value = response?.status === 400
  if (failed.value) return
  open.value = false
  emit('deleted')
}
</script>

<template>
  <AppDialog v-model:open="open" :title="t('page.deleteQuestion')">
    <p class="mb-2 font-bold wrap-anywhere"><bdi>{{ page.title }}</bdi></p>
    <p>{{ t('page.deleteText') }}</p>
    <div role="alert"><p v-if="failed" class="mt-2 font-bold text-accent">{{ t(refused ? 'restrict.deleteRefused' : 'error.connection') }}</p></div>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton variant="danger" :aria-busy="busy" @click="remove">{{ t(busy ? 'state.loading' : 'page.delete') }}</AppButton>
    </template>
  </AppDialog>
</template>
