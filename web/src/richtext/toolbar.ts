import { computed, ref, type Ref } from 'vue'

/** A toolbar is one stop for Tab. The arrow keys move inside it. */
export function useToolbar(tools: Ref<{ disabled?: boolean }[]>) {
  const current = ref(0)
  function move(event: KeyboardEvent) {
    const buttons = [...(event.currentTarget as HTMLElement).querySelectorAll<HTMLButtonElement>('button')]
    const forward = document.documentElement.dir === 'rtl' ? 'ArrowLeft' : 'ArrowRight'
    if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return
    event.preventDefault()
    const step = event.key === forward ? 1 : buttons.length - 1
    let to = current.value
    do to = (to + step) % buttons.length
    while (buttons[to]!.disabled && to !== current.value)
    current.value = to
    buttons[to]!.focus()
  }
  // A disabled button can't take focus, so then the first other one is the stop.
  const stop = computed(() => (tools.value[current.value]?.disabled ? tools.value.findIndex((tool) => !tool.disabled) : current.value))
  return { current, stop, move }
}
