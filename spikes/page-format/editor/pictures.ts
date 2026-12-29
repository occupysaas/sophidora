import type { InjectionKey } from 'vue'
import type { Schemas } from '../api/client'
import type { Node } from './doc.ts'

/** The issue that the texts on a page belong to, for the pictures in them. */
export interface Pictures {
  issue: () => string
  files: () => Schemas['Attachment'][]
  /** Whether this person can add files to it. */
  canAdd: () => boolean
  /** Files were added. */
  changed: () => unknown
}
export const picturesKey: InjectionKey<Pictures> = Symbol('pictures')

export const pictureTypes = ['image/png', 'image/jpeg', 'image/gif']

/** The ID of the file that a picture shows. Undefined for one at another address
 * or from another tracker, which is never loaded. */
export function pictureId(media: Node | undefined): string | undefined {
  const { type, id } = media?.attrs ?? {}
  return type === 'file' && typeof id === 'string' && /^[1-9]\d*$/.test(id) ? id : undefined
}
export const pictureText = (media: Node | undefined) => (typeof media?.attrs?.alt === 'string' ? media.attrs.alt : '')

/** A picture as documents have it. */
export const newPicture = (id: string): Node => ({ type: 'mediaSingle', attrs: { layout: 'center' }, content: [{ type: 'media', attrs: { type: 'file', id, collection: '' } }] })
