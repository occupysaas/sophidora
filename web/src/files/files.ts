import { ref } from 'vue'
import { api, type Schemas } from '../api/client'

export type FileOnPage = Schemas['Attachment']

/** Goes up when files changed. A browser shows a picture that it has loaded once
 * again without asking, unless its address is another one. */
export const fresh = ref(0)

/** The address of a file by its name, as the text of a page has it. */
export function fileUrl(page: string, name: string, size?: 'small' | 'large') {
  return `/api/sophidora/1/pages/${page}/file?name=${encodeURIComponent(name)}${size ? `&size=${size}` : ''}${fresh.value ? `&fresh=${fresh.value}` : ''}`
}

/** The types that browsers show in a page. */
export const isPicture = (type: string) => ['image/png', 'image/jpeg', 'image/gif', 'image/webp'].includes(type)

export function sizeText(bytes: number, locale: string) {
  const units = ['byte', 'kilobyte', 'megabyte', 'gigabyte']
  const step = Math.min(units.length - 1, bytes < 1 ? 0 : Math.floor(Math.log2(bytes) / 10))
  return new Intl.NumberFormat(locale, { style: 'unit', unit: units[step], unitDisplay: step ? 'short' : 'long', maximumFractionDigits: 1 }).format(bytes / 1024 ** step)
}

/** Adds a file to a page. One with the same name gets a new version. Returns
 * nothing if that failed. */
export async function upload(page: string, file: Blob, name: string): Promise<FileOnPage | undefined> {
  const form = new FormData()
  form.append('file', file, name)
  const { data } = await api.POST('/api/sophidora/1/pages/{id}/attachments', { params: { path: { id: page } }, body: form as never, bodySerializer: (body) => body as never }).catch(() => ({ data: undefined }))
  return data
}

/** Adds a number to a name that the page has already, so that adding a picture to
 * the text never changes another one. */
export async function freeName(page: string, name: string) {
  const dot = name.lastIndexOf('.') > 0 ? name.lastIndexOf('.') : name.length
  for (let n = 1; ; n++) {
    const filename = n === 1 ? name : `${name.slice(0, dot)} (${n})${name.slice(dot)}`
    const { data } = await api.GET('/wiki/api/v2/pages/{id}/attachments', { params: { path: { id: page }, query: { filename, limit: 1 } } })
    if (!data) throw new Error()
    if (!data.results.length) return filename
  }
}
