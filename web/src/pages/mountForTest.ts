import { createApp, h, type Component } from 'vue'
import { i18n } from '../i18n'

/** Shows a component without the rest of the app. */
export function mount(component: Component, props: object) {
  const root = document.createElement('div')
  createApp(() => h(component, props)).use(i18n).mount(root)
  return root
}
