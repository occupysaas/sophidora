<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import AppButton from '../ui/AppButton.vue'
import CheckBox from '../ui/CheckBox.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'

const { t } = useI18n()
const settings = ref<Schemas['NotificationSettings']>()
const failed = ref(false)
const busy = ref(false)
async function load() {
  failed.value = false
  settings.value = (await api.GET('/api/sophidora/1/notification-settings').catch(() => ({ data: undefined }))).data
  failed.value = !settings.value
}
void load()
async function set(email: boolean) {
  if (busy.value || !settings.value) return
  const before = settings.value
  settings.value = { ...before, email }
  busy.value = true
  const { data } = await api.PUT('/api/sophidora/1/notification-settings', { body: { email } }).catch(() => ({ data: undefined }))
  busy.value = false
  failed.value = !data
  settings.value = data ?? before
}
</script>

<template>
  <section>
    <h2 class="mb-2 text-lg font-bold">{{ t('notifications.title') }}</h2>
    <CheckBox v-if="settings" :model-value="settings.email" :label="t('notifications.email')" :hint="settings.available ? undefined : t('notifications.emailOff')" @update:model-value="set" />
    <LoadingSpinner v-else-if="!failed" />
    <div role="alert" class="grid justify-items-start gap-2">
      <p v-if="failed" class="font-bold text-accent">{{ t('error.connection') }}</p>
      <AppButton v-if="failed && !settings" @click="load">{{ t('error.retry') }}</AppButton>
    </div>
  </section>
</template>
