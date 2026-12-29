<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import FormField from '../ui/FormField.vue'
import IconButton from '../ui/IconButton.vue'
import SearchInput from '../ui/SearchInput.vue'
import { labels } from './labels'

const props = defineProps<{ page: Schemas['Page']; labels: string[] }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ saved: [labels: string[]] }>()
const { t } = useI18n()
const id = useId()
const chosen = ref<string[]>([])
const picked = ref('')
const busy = ref(false)
const problem = ref('')
const added = computed(() => chosen.value.filter((l) => !props.labels.includes(l)))
const removed = computed(() => props.labels.filter((l) => !chosen.value.includes(l)))
watch(open, (shown) => {
  if (!shown) return
  chosen.value = props.labels
  picked.value = problem.value = ''
}, { immediate: true })

const find = labels((name) => t('labels.new', { name }))
function add(name: string) {
  picked.value = ''
  if (name && !chosen.value.includes(name)) chosen.value = [...chosen.value, name].sort()
}
async function save() {
  if (busy.value) return
  busy.value = true
  problem.value = ''
  // Only what changed, so that nobody undoes what someone else did meanwhile.
  const { data, response } = await api.POST('/api/sophidora/1/pages/{id}/labels', { params: { path: { id: props.page.id } }, body: { add: added.value, remove: removed.value } }).catch(() => ({ data: undefined, response: undefined }))
  busy.value = false
  if (!data) {
    problem.value = t(response?.status === 400 ? 'labels.full' : response?.status === 403 ? 'removed.refused' : 'error.connection')
    return
  }
  open.value = false
  emit('saved', data.labels)
}
</script>

<template>
  <AppDialog v-model:open="open" :title="t('labels.title')" :dirty="added.length + removed.length > 0">
    <form :id="id" novalidate @submit.prevent="save">
      <FormField :label="t('labels.add')" :hint="t('labels.hint')"><SearchInput v-model="picked" data-start :search="find" @choose="add($event.value)" /></FormField>
      <ul v-if="chosen.length" role="list" :aria-label="t('labels.title')" class="divide-y divide-hair border-y border-hair">
        <li v-for="l in chosen" :key="l" class="flex items-center gap-2 py-1">
          <p class="min-w-0 grow wrap-anywhere"><bdi>{{ l }}</bdi></p>
          <IconButton icon="close" :label="t('group.remove', { name: l })" @click="chosen = chosen.filter((o) => o !== l)" />
        </li>
      </ul>
      <p v-else class="text-muted">{{ t('labels.none') }}</p>
      <div role="alert"><p v-if="problem" class="mt-4 font-bold text-accent">{{ problem }}</p></div>
    </form>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton type="submit" :form="id" variant="primary" :aria-busy="busy">{{ t(busy ? 'state.loading' : 'action.save') }}</AppButton>
    </template>
  </AppDialog>
</template>
