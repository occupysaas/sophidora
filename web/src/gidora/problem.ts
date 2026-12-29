import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'

/** What went wrong while connecting Gidora. The server says so in the address of
 * the page that it returns to, from where this takes it away again. */
export function useGidoraProblem() {
  const { t } = useI18n()
  const [route, router] = [useRoute(), useRouter()]
  const problem = ref('')
  watch(() => route.query.gidora, (value) => {
    if (typeof value !== 'string' || !value) return
    problem.value = t(value === 'denied' ? 'gidora.connectDenied' : 'gidora.connectFailed')
    const { gidora: _, ...rest } = route.query
    void router.replace({ query: rest, hash: route.hash })
  }, { immediate: true })
  return problem
}
