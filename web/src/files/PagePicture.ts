import { defineComponent, h, ref } from 'vue'
import { fileUrl } from './files'

/** A picture in the text of a page. If there is no such file, or it can't be
 * shown, its name is there instead. */
export default defineComponent({
  props: { page: { type: String, required: true }, name: { type: String, required: true }, alt: { type: String, default: '' }, width: Number, missing: { type: String, required: true } },
  setup(props) {
    const failed = ref(false)
    return () => failed.value
      ? h('span', { class: 'page-unknown' }, props.missing)
      : h('img', { class: 'page-picture', src: fileUrl(props.page, props.name, 'large'), alt: props.alt || props.name, width: props.width, loading: 'lazy', onError: () => (failed.value = true) })
  },
})
