<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppButton from '../ui/AppButton.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import { connectUrl, disconnectGidora, loadGidoraStatus, useGidoraStatus } from './gidora'
import { useGidoraProblem } from './problem'

const { t } = useI18n()
const status = useGidoraStatus()
const busy = ref(false)
const failed = ref(false)
const problem = useGidoraProblem()

async function disconnect() {
  if (busy.value) return
  busy.value = true
  failed.value = false
  problem.value = ''
  const ok = await disconnectGidora()
  if (!ok) failed.value = true
  else await loadGidoraStatus(true)
  busy.value = false
}
</script>

<template>
  <section v-if="status?.enabled">
    <h2 class="mb-2 text-lg font-bold">{{ t('gidora.title') }}</h2>
    <p class="mb-3 text-sm text-muted wrap-anywhere">
      {{ status.connected ? t('gidora.connectedTo', { url: status.url }) : t('gidora.notConnectedTo', { url: status.url }) }}
    </p>
    <div role="alert"><p v-if="failed || problem" class="mb-3 font-bold text-accent">{{ failed ? t('gidora.disconnectFailed') : problem }}</p></div>
    <div class="flex flex-wrap items-center gap-3">
      <a
        v-if="!status.connected"
        :href="connectUrl('/account')"
        class="inline-flex min-h-11 items-center rounded border border-accent bg-accent px-4 py-2 font-bold text-accent-ink hover:bg-accent-hover"
      >{{ t('gidora.connect') }}</a>
      <AppButton v-else :disabled="busy" @click="disconnect">{{ t('gidora.disconnect') }}</AppButton>
      <LoadingSpinner v-if="busy" />
    </div>
  </section>
</template>
