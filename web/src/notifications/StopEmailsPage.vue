<script setup lang="ts">
import { nextTick, ref, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { api } from '../api/client'
import AppButton from '../ui/AppButton.vue'
import PageHeader from '../ui/PageHeader.vue'

const { t } = useI18n()
const route = useRoute()
const busy = ref(false)
const done = ref(false)
const problem = ref('')
const stopped = useTemplateRef<HTMLElement>('stopped')

// From Gidora. It needs a click, because mail scanners open every link.
async function stop() {
  if (busy.value) return
  busy.value = true
  const { response } = await api.POST('/email/stop/{token}', { params: { path: { token: String(route.params.token) } } }).catch(() => ({ response: undefined }))
  busy.value = false
  done.value = !!response?.ok
  problem.value = done.value ? '' : t(response?.status === 404 ? 'email.stopWrong' : 'error.connection')
  if (done.value) void nextTick(() => stopped.value?.focus())
}
</script>

<template>
  <PageHeader :title="t('email.stop')" />
  <div class="grid max-w-prose justify-items-start gap-4">
    <p v-if="done" ref="stopped" tabindex="-1">{{ t('email.stopped') }}</p>
    <template v-else>
      <p>{{ t('email.stopText') }}</p>
      <AppButton variant="primary" :aria-busy="busy" @click="stop">{{ t(busy ? 'state.loading' : 'email.stop') }}</AppButton>
    </template>
    <p role="alert" class="font-bold text-accent">{{ problem }}</p>
  </div>
</template>
