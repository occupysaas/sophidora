import { nextTick } from 'vue'

/** After a refused form: goes to its first field with an error. */
export async function focusError(form: string | HTMLElement | null) {
  await nextTick()
  const root = typeof form === 'string' ? document.querySelector(form) : form
  root?.querySelector<HTMLElement>('[aria-invalid=true]')?.focus()
}
