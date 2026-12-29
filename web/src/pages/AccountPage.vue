<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useSessionStore } from '../stores/session'
import EmailSetting from '../notifications/EmailSetting.vue'
import GidoraSetting from '../gidora/GidoraSetting.vue'
import AppButton from '../ui/AppButton.vue'
import PageHeader from '../ui/PageHeader.vue'

const { t } = useI18n()
const session = useSessionStore()
const busy = ref(false)
const failed = ref(false)

async function signOut() {
  busy.value = true
  failed.value = false
  const { done, url } = await session.signOut()
  if (url) location.assign(url)
  failed.value = !done
  busy.value = false
}
</script>

<template>
  <PageHeader :title="t('account.title')"><AppButton :disabled="busy" @click="signOut">{{ t('account.signOut') }}</AppButton></PageHeader>
  <div role="alert"><p v-if="failed" class="mb-4 font-bold text-accent">{{ t('account.signOutFailed') }}</p></div>
  <dl v-if="session.user" class="grid max-w-prose gap-4">
    <div><dt class="text-muted">{{ t('account.name') }}</dt><dd class="font-bold"><bdi>{{ session.user.name }}</bdi></dd></div>
    <div><dt class="text-muted">{{ t('signIn.email') }}</dt><dd class="font-bold wrap-anywhere"><bdi>{{ session.user.email }}</bdi></dd></div>
  </dl>
  <p v-if="session.user?.administrator" class="mt-4 inline-block rounded bg-selected px-3 py-1 font-bold text-selected-ink">{{ t('account.administrator') }}</p>
  <EmailSetting v-if="session.user" class="mt-8 max-w-prose" />
  <GidoraSetting v-if="session.user" class="mt-8 max-w-prose" />
</template>
