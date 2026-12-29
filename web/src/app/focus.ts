import { nextTick } from 'vue'

/** After a refused form: goes to its first field with an error. */
export async function focusError(form: string) {
  await nextTick()
  document.querySelector<HTMLElement>(`${form} [aria-invalid=true]`)?.focus()
}
