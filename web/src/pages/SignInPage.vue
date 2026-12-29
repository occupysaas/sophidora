<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api/client'
import { focusError } from '../app/focus'
import { afterSignIn } from '../router'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import FormField from '../ui/FormField.vue'
import PageHeader from '../ui/PageHeader.vue'
import TextInput from '../ui/TextInput.vue'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const session = useSessionStore()
const email = ref('')
const password = ref('')
const tried = ref(false)
const busy = ref(false)
const problem = ref<'wrong' | 'limited' | 'failed'>()
const emailError = computed(() => (tried.value && !email.value.trim() ? t('signIn.emailMissing') : ''))
const passwordError = computed(() => (tried.value && !password.value ? t('signIn.passwordMissing') : ''))

/** The sign-in provider's name, if there is one. */
const provider = ref<string>()
const destination = computed(() => afterSignIn(route.query.to))
const failures: Record<string, string> = {
  'oidc-unavailable': 'oidc.unavailable',
  'oidc-refused': 'oidc.refused',
  'oidc-expired': 'oidc.expired',
  'oidc-unverified': 'oidc.unverified',
  'oidc-no-account': 'oidc.noAccount',
  'oidc-inactive': 'oidc.inactive',
}
const failure = ref('')
const signedOut = ref(false)

onMounted(async () => {
  const { error, 'signed-out': back, ...query } = route.query
  signedOut.value = back !== undefined
  if (error !== undefined) failure.value = failures[String(error)] ?? 'oidc.failed'
  if (error !== undefined || signedOut.value) void router.replace({ query })
  const { data } = await api.GET('/api/sophidora/1/sign-in').catch(() => ({ data: undefined }))
  if (data?.singleSignOn) provider.value = data.name
})

async function submit() {
  failure.value = ''
  tried.value = true
  if (emailError.value || passwordError.value) return focusError('#sign-in')
  if (busy.value) return
  busy.value = true
  problem.value = undefined
  const result = await session.signIn(email.value, password.value)
  if (result === 'done') await router.replace(destination.value)
  else problem.value = result
  busy.value = false
}
</script>

<template>
  <div class="mx-auto max-w-sm">
    <PageHeader :title="t('signIn.title')" />
    <div role="alert"><p v-if="failure" class="mb-4 font-bold text-accent">{{ t(failure) }}</p></div>
    <p role="status" :class="{ 'mb-4': signedOut }">{{ signedOut ? t('oidc.signedOut') : '' }}</p>
    <!-- The page checks the fields itself, so messages are in the chosen language. -->
    <form id="sign-in" novalidate @submit.prevent="submit">
      <FormField :label="t('signIn.email')" :error="emailError"><TextInput v-model="email" type="email" autocomplete="username" /></FormField>
      <FormField :label="t('signIn.password')" :error="passwordError"><TextInput v-model="password" type="password" autocomplete="current-password" /></FormField>
      <div role="alert">
        <p v-if="problem" class="mb-4 font-bold text-accent">{{ t(problem === 'failed' ? 'error.connection' : `signIn.${problem}`) }}</p>
      </div>
      <AppButton type="submit" variant="primary" class="w-full" :aria-busy="busy">{{ t(busy ? 'state.loading' : 'signIn.submit') }}</AppButton>
    </form>
    <AppButton v-if="provider !== undefined" class="mt-3 w-full text-center" :href="`/api/sophidora/1/oidc/start?return=${encodeURIComponent(destination)}`">
      <i18n-t keypath="oidc.signIn" tag="span" class="min-w-0"><template #name><bdi>{{ provider || t('signIn.other') }}</bdi></template></i18n-t>
    </AppButton>
  </div>
</template>
