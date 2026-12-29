import { computed, nextTick, reactive, ref, shallowRef } from 'vue'

export type Part<T> = { results: T[]; _links: { next?: string } }
export type CursorList<T> = ReturnType<typeof useCursorList<T>>

/** A list that the server gives in parts. `load` gets one, and returns nothing
 * if that failed. Going back asks again with a cursor from before. `heading` is
 * what has the focus after that. */
export function useCursorList<T>(load: (cursor: string | undefined) => Promise<Part<T> | undefined>, heading = () => document.querySelector<HTMLElement>('main h1')) {
  const items = shallowRef<T[]>([])
  const state = ref<'loading' | 'failed' | 'done'>('loading')
  // Where each part up to this one starts. The first has no cursor.
  const starts = ref<(string | undefined)[]>([undefined])
  const following = ref<string>()
  let latest = 0

  async function show(to: (string | undefined)[]) {
    const mine = ++latest
    starts.value = to
    state.value = 'loading'
    const part = await load(to.at(-1)).catch(() => undefined)
    if (mine !== latest) return
    items.value = part?.results ?? []
    following.value = part?._links.next && (new URL(part._links.next, 'http://site').searchParams.get('cursor') ?? undefined)
    state.value = part ? 'done' : 'failed'
  }
  /** The button that was used can be gone, and the new part starts at the top. */
  async function turn(to: (string | undefined)[]) {
    await show(to)
    await nextTick()
    heading()?.focus()
  }
  return reactive({
    items,
    state,
    hasPrevious: computed(() => state.value === 'done' && starts.value.length > 1),
    hasNext: computed(() => state.value === 'done' && !!following.value),
    /** Starts again at the first part. */
    restart: () => show([undefined]),
    reload: () => show(starts.value),
    next: () => turn([...starts.value, following.value]),
    previous: () => turn(starts.value.slice(0, -1)),
  })
}
