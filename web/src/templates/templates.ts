import { api, type Schemas } from '../api/client'
import type { Doc, Node } from '../richtext/doc'
import type { Choice } from '../ui/search'

type Translate = (key: string) => string

// The templates that come with Sophidora, in the language of whoever uses one.
const text = (words: string): Node[] => (words ? [{ type: 'text', text: words }] : [])
const paragraph = (words = ''): Node => ({ type: 'paragraph', content: text(words) })
const heading = (words: string): Node => ({ type: 'heading', attrs: { level: 1 }, content: text(words) })
const list = (type: 'bulletList' | 'orderedList'): Node => ({ type, content: [{ type: 'listItem', content: [paragraph()] }] })
const parts = {
  meeting: { people: 'bulletList', topics: 'bulletList', decisions: 'bulletList', nextSteps: 'bulletList' },
  decision: { question: '', options: 'bulletList', decision: '', reasons: 'bulletList' },
  howTo: { needed: 'bulletList', steps: 'orderedList', trouble: '' },
  project: { goal: '', excluded: 'bulletList', people: 'bulletList', dates: 'bulletList' },
} as const
type BuiltIn = keyof typeof parts
export const builtIn = Object.keys(parts) as BuiltIn[]
export const builtInText = (name: BuiltIn, t: Translate): Doc => ({
  type: 'doc',
  content: Object.entries(parts[name]).flatMap(([part, type]) => [heading(t(`templates.${part}`)), type ? list(type) : paragraph()]),
})

/** Those that a new page in a space can start from: its own, the server's, and ours. */
export async function choices(space: string, t: Translate): Promise<Choice[]> {
  const lists = await Promise.all([space, undefined].map((spaceId) => api.GET('/api/sophidora/1/templates', { params: { query: { spaceId } } })))
  if (lists.some((l) => !l.data)) throw new Error()
  return [...lists.flatMap((l) => l.data!.results.map((o) => ({ value: o.id, label: o.name }))), ...ours(t)]
}
export const ours = (t: Translate): Choice[] => builtIn.map((name) => ({ value: name, label: t(`templates.name.${name}`) }))

/** The text of one from `choices`. */
export async function textOf(value: string, t: Translate): Promise<Schemas['Document'] | undefined> {
  if (builtIn.includes(value as BuiltIn)) return builtInText(value as BuiltIn, t)
  return (await api.GET('/api/sophidora/1/templates/{id}', { params: { path: { id: value } } })).data?.document
}

/** A page's text without the marks of its comments, which stay with the page. */
export function withoutComments<T extends { content?: Node[] }>(node: T): T {
  return {
    ...node,
    ...(node.content && {
      content: node.content.map((child) => withoutComments(child.marks ? { ...child, marks: child.marks.filter((m) => m.type !== 'comment') } : child)),
    }),
  }
}
