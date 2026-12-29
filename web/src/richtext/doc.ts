import type { Schemas } from '../api/client'

export type Doc = Schemas['Document']
export type Node = Schemas['DocumentNode']
export type Mark = Schemas['DocumentMark']

/** Other addresses, such as javascript:, could run code. */
export const isSafeLink = (href: unknown): href is string => typeof href === 'string' && /^(?:https?:\/\/|mailto:|tel:|\/(?![/\\])|#)/i.test(href)

/** Formatting that pages can have, and the element that shows it. Names from a
 * page never become elements unless they are here. */
export const formats: Record<string, string> = { b: 'strong', strong: 'strong', i: 'em', em: 'em', u: 'u', s: 's', del: 'del', small: 'small', code: 'code', tt: 'code', sub: 'sub', sup: 'sup' }

/** The direction of the first letter, or undefined if there is none. Lists and
 * tables need it: `dir="auto"` skips the lines in them, which have their own. */
export function textDirection(text: string): 'ltr' | 'rtl' | undefined {
  const letter = /\p{L}/u.exec(text)?.[0]
  if (letter) return /[\p{Script=Hebrew}\p{Script=Arabic}\p{Script=Syriac}\p{Script=Thaana}\p{Script=Nko}]/u.test(letter) ? 'rtl' : 'ltr'
}
export const allText = (node: Node): string => (node.text ?? '') + (node.content ?? []).map(allText).join('')

/** Where a numbered list starts, if not at 1. */
export function startOf(attrs: Node['attrs']): number | undefined {
  const start = Number((attrs?.storage as Record<string, string> | undefined)?.start)
  return Number.isInteger(start) && start !== 1 ? start : undefined
}
