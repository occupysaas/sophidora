<script setup lang="ts">
import { ref, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import { useCursorList } from '../ui/cursorList'
import EmptyState from '../ui/EmptyState.vue'
import IconButton from '../ui/IconButton.vue'
import ListPager from '../ui/ListPager.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PermissionDialog from './PermissionDialog.vue'
import { rights } from './rights'

// Who may do what in a space.
const props = defineProps<{ space: string }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ changed: [] }>()
const { t } = useI18n()
const heading = useTemplateRef<HTMLElement>('heading')
const editing = ref(false)
const entry = ref<Schemas['SpacePermission']>()

const list = useCursorList<Schemas['SpacePermission']>(async (cursor) =>
  (await api.GET('/api/sophidora/1/spaces/{id}/permissions', { params: { path: { id: props.space }, query: { cursor } } })).data, () => heading.value)
watch(open, (shown) => shown && list.restart(), { immediate: true })

function edit(chosen?: Schemas['SpacePermission']) {
  entry.value = chosen
  editing.value = true
}
function saved() {
  void list.reload()
  emit('changed')
}
const allowed = (e: Schemas['SpacePermission']) => rights.filter((r) => e.allows.includes(r.right)).map((r) => t(r.label))
</script>

<template>
  <AppDialog v-model:open="open" large :title="t('permission.title')">
    <div class="mb-4 flex flex-wrap items-center gap-4">
      <p ref="heading" tabindex="-1" class="min-w-0 grow basis-60 text-muted outline-none">{{ t('permission.always') }}</p>
      <AppButton variant="primary" @click="edit()">{{ t('permission.add') }}</AppButton>
    </div>
    <LoadingSpinner v-if="list.state === 'loading'" />
    <EmptyState v-else-if="list.state === 'failed'" :title="t('error.title')" :text="t('error.text')"><AppButton @click="list.reload">{{ t('error.retry') }}</AppButton></EmptyState>
    <EmptyState v-else-if="list.items.length === 0" :title="t('permission.none')" />
    <ul v-else role="list" class="divide-y divide-hair border-y border-hair">
      <li v-for="e in list.items" :key="e.kind + e.id" class="flex flex-wrap items-center gap-x-4 gap-y-2 py-3">
        <div class="min-w-0 grow basis-60">
          <p class="font-bold wrap-anywhere"><bdi>{{ e.kind === 'everyone' ? t('permission.everyone') : e.name }}</bdi><span v-if="e.kind === 'group'" class="ms-2 rounded bg-tag px-2 text-sm">{{ t('permission.group') }}</span></p>
          <ul role="list" class="flex flex-wrap gap-x-4 text-sm text-muted"><li v-for="label in allowed(e)" :key="label">{{ label }}</li></ul>
        </div>
        <IconButton icon="edit" :label="t('permission.editFor', { name: e.kind === 'everyone' ? t('permission.everyone') : e.name })" @click="edit(e)" />
      </li>
    </ul>
    <ListPager :list="list" />
    <PermissionDialog v-model:open="editing" :space="space" :entry="entry" :listed="list.items" @saved="saved" />
  </AppDialog>
</template>
