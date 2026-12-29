<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import DocumentView from '../pages/DocumentView'
import ChoiceMenu from '../ui/ChoiceMenu.vue'
import type { Comment } from './comments'

const props = defineProps<{ comment: Comment }>()
const emit = defineEmits<{ change: []; delete: [] }>()
const { t, locale } = useI18n()
const actions = computed(() => [
  ...(props.comment.canEdit ? [{ value: 'change' as const, label: t('action.edit') }] : []),
  ...(props.comment.canDelete ? [{ value: 'delete' as const, label: t('comment.delete') }] : []),
])
const date = (value: string) => new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(value))
</script>

<template>
  <div>
    <div class="flex min-h-11 items-center gap-2">
      <p class="min-w-0 grow wrap-anywhere"><bdi class="font-bold">{{ comment.authorName }}</bdi> <span class="text-sm text-muted"><bdi>{{ date(comment.createdAt) }}</bdi><template v-if="comment.version > 1"> · {{ t('comment.edited') }}</template></span></p>
      <ChoiceMenu v-if="actions.length" icon="more" :label="t('comment.actions', { name: comment.authorName })" :options="actions" @choose="$event === 'change' ? emit('change') : emit('delete')" />
    </div>
    <DocumentView :document="comment.document" :page="comment.pageId" />
  </div>
</template>
