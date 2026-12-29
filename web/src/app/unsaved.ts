import { onScopeDispose } from 'vue'

const checks = new Set<() => boolean>()

/** Asks before the page is left while `check` says there are unsaved changes. */
export function useUnsaved(check: () => boolean) {
  checks.add(check)
  onScopeDispose(() => checks.delete(check))
}
export const hasUnsaved = () => [...checks].some((check) => check())
