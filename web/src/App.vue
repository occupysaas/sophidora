<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api } from './api/client'
import NavLinks from './app/NavLinks.vue'
import NewsBell from './notifications/NewsBell.vue'
import PageTree from './pages/PageTree.vue'
import { hasUnsaved } from './app/unsaved'
import { collator, languages, type Locale } from './i18n'
import { useLocaleStore } from './stores/locale'
import { useSessionStore } from './stores/session'
import { themes, useThemeStore } from './stores/theme'
import AppButton from './ui/AppButton.vue'
import AppDialog from './ui/AppDialog.vue'
import ChoiceMenu from './ui/ChoiceMenu.vue'
import EmptyState from './ui/EmptyState.vue'
import IconButton from './ui/IconButton.vue'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const locale = useLocaleStore()
const theme = useThemeStore()
const session = useSessionStore()
const signedIn = computed(() => session.status === 'signedIn')
const reload = () => location.reload()
const language = computed<Locale>({ get: () => locale.locale, set: locale.choose })
const languageOptions = computed(() => languages.map((l) => ({ value: l.code, label: l.name, lang: l.code }))
  .sort((a, b) => collator.value.compare(a.label, b.label)))
const themeNames = { system: 'theme.system', light: 'theme.light', dark: 'theme.dark' }
const themeOptions = computed(() => themes.map((value) => ({ value, label: t(themeNames[value]) })))
const menuOpen = ref(false)
// The tree stays while the next page of the space loads.
const inSpace = computed(() => /^\/(spaces|pages)\/./.test(route.path))
const skip = () => document.getElementById('main')?.focus()

watch([() => route.meta.title, language], ([title]) => {
  document.title = title ? `${t(title)} · Sophidora` : 'Sophidora'
}, { immediate: true, flush: 'post' })

// Emails are in the language that someone last chose here.
watch([() => session.user?.id, language], ([person, code]) => {
  if (!person) return
  const told = `${person} ${code}`
  try {
    if (localStorage.getItem('sophidora.told') === told) return
  } catch {
    // Storage can be blocked. Then the server hears it again.
  }
  void api.PUT('/api/sophidora/1/notification-settings', { body: { language: code } }).then(({ data }) => data && localStorage.setItem('sophidora.told', told)).catch(() => undefined)
}, { immediate: true })

// When the session ends, ask to sign in and then come back here.
watch(() => session.status, (status) => {
  if (status === 'signedOut' && route.matched.length > 0 && !route.meta.public) void router.push({ path: '/sign-in', query: { to: route.fullPath } })
})

// Ask before unsaved changes are lost, by going to another page or closing the tab.
const leaving = ref(false)
let answer: ((leave: boolean) => void) | undefined
router.beforeEach((to, from) => {
  if (to.path === from.path || !hasUnsaved()) return
  answer?.(false)
  leaving.value = true
  return new Promise<boolean>((resolve) => (answer = resolve))
})
function reply(leave: boolean) {
  answer?.(leave)
  answer = undefined
  leaving.value = false
}
watch(leaving, (isOpen) => !isOpen && reply(false))
const onUnload = (event: BeforeUnloadEvent) => hasUnsaved() && event.preventDefault()
addEventListener('beforeunload', onUnload)
onBeforeUnmount(() => removeEventListener('beforeunload', onUnload))

// After moving to another page, start keyboards and screen readers at its heading,
// or where the page says.
router.afterEach(async (to, from, failure) => {
  menuOpen.value = false
  if (failure || from.matched.length === 0 || to.path === from.path) return
  await nextTick()
  requestAnimationFrame(() => (document.querySelector<HTMLElement>('main [data-start]') ?? document.querySelector<HTMLElement>('main h1'))?.focus({ preventScroll: true }))
})
</script>

<template>
  <div class="flex min-h-dvh flex-col">
    <a href="#main" class="sr-only z-20 bg-bg font-bold text-accent focus:not-sr-only focus:absolute focus:p-3" @click.prevent="skip">{{ t('nav.skip') }}</a>
    <header class="flex min-h-16 items-center gap-2 border-b-4 border-rule bg-black px-2 text-white sm:px-4">
      <IconButton v-if="signedIn" class="lg:hidden" icon="menu" :label="t('nav.open')" @click="menuOpen = true" />
      <RouterLink to="/" class="px-2 text-xl leading-11 font-bold tracking-wide" dir="ltr" translate="no">SOPHI<span class="text-brand">DORA</span></RouterLink>
      <div class="ms-auto flex items-center gap-1">
        <ChoiceMenu v-model="theme.theme" icon="theme" :label="t('theme.label')" :options="themeOptions" />
        <ChoiceMenu v-model="language" icon="globe" :label="t('language.label')" :options="languageOptions" />
        <!-- There isn't enough space on phones. The menu has it, too. -->
        <IconButton v-if="signedIn" class="max-sm:hidden" to="/search" icon="search" :label="t('search.title')" />
        <NewsBell v-if="signedIn" :key="session.user?.id" />
        <IconButton v-if="signedIn" to="/account" icon="account" :label="t('account.title')" />
      </div>
    </header>
    <p v-if="locale.failed" role="alert" class="p-4 font-bold text-accent">{{ t('language.failed') }}</p>
    <div class="flex grow">
      <nav v-if="signedIn" :aria-label="t('nav.label')" class="hidden w-72 shrink-0 border-e-4 border-rule py-4 lg:block"><NavLinks /><PageTree v-if="inSpace" /></nav>
      <main id="main" tabindex="-1" class="min-w-0 grow px-4 py-6 outline-none sm:px-8">
        <EmptyState v-if="session.status === 'failed' && !route.meta.public" :title="t('error.title')" :text="t('error.text')"><AppButton @click="reload">{{ t('error.retry') }}</AppButton></EmptyState>
        <RouterView v-else />
      </main>
    </div>
    <AppDialog v-model:open="menuOpen" side :title="t('nav.label')"><nav :aria-label="t('nav.label')"><NavLinks /><PageTree v-if="inSpace && menuOpen" /></nav></AppDialog>
    <AppDialog v-model:open="leaving" :title="t('dialog.discardQuestion')">
      <p>{{ t('dialog.leaveText') }}</p>
      <template #footer>
        <AppButton @click="reply(false)">{{ t('dialog.keepEditing') }}</AppButton>
        <AppButton variant="danger" @click="reply(true)">{{ t('dialog.discard') }}</AppButton>
      </template>
    </AppDialog>
  </div>
</template>
