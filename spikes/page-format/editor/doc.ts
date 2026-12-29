// The API's types are left out of this copy.

/** A rich text document in the format of the API. */
export type Doc = { type: 'doc'; version?: number; content: unknown[] }

export interface Mark {
  type: string
  attrs?: Record<string, unknown>
}
/** One part of a document. Its type may be one that Gidora doesn't know. */
export interface Node {
  type: string
  text?: string
  attrs?: Record<string, unknown>
  marks?: Mark[]
  content?: Node[]
}

export const nodes = (doc: Doc) => doc.content as unknown as Node[]

/** Whether a link may be followed. Others could run a script. */
export const isSafeLink = (href: unknown): href is string => typeof href === 'string' && /^(?:https?:\/\/|mailto:|tel:|\/(?![/\\])|#)/i.test(href)

/** The direction of the first letter, or undefined if there is none. */
export function textDirection(text: string): 'ltr' | 'rtl' | undefined {
  const letter = /\p{L}/u.exec(text)?.[0]
  if (letter) return /[\p{Script=Hebrew}\p{Script=Arabic}\p{Script=Syriac}\p{Script=Thaana}\p{Script=Nko}]/u.test(letter) ? 'rtl' : 'ltr'
}
export const allText = (node: Node): string => (node.text ?? '') + (node.content ?? []).map(allText).join('')

const inlineTypes = new Set(['text', 'hardBreak', 'mention', 'emoji', 'date', 'status', 'inlineCard', 'mediaInline'])
/** Whether this kind of content sits inside a line of text. */
export const isInline = (node: Node) => inlineTypes.has(node.type)
/** Mentions, emoji and some others carry their text. */
export const inlineText = (node: Node) => (isInline(node) && typeof node.attrs?.text === 'string' ? node.attrs.text : undefined)

/** Whether there is nothing but blank lines. The server refuses such comments. */
export const isBlank = (doc: Doc) =>
  nodes(doc).every((n) => n.type === 'paragraph' && (n.content ?? []).every((part) => part.type === 'hardBreak' || (part.type === 'text' && !part.text?.trim())))

/** How many characters of text it has, as the server counts them. */
export function textLength(doc: Doc | null): number {
  const count = (node: Node): number => [...(node.text ?? '')].length + (node.content ?? []).reduce((sum, n) => sum + count(n), 0)
  return doc ? nodes(doc).reduce((sum, n) => sum + count(n), 0) : 0
}
