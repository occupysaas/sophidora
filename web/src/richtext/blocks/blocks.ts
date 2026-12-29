// The macros that we show as blocks of our own. In a page they stay macros, with
// all of their settings.
import { allText, type Doc, type Node } from '../doc'
import { isHidden } from './macros'

type Attrs = Record<string, unknown>
interface Setting { name?: string; value?: string; source?: string }

export const panels = ['info', 'tip', 'note', 'warning', 'panel'] as const
export type Panel = (typeof panels)[number]
export const isPanel = (name: unknown): name is Panel => panels.includes(name as Panel)
export const panelNames = { info: 'blocks.info', tip: 'blocks.tip', note: 'blocks.note', warning: 'blocks.warning', panel: 'blocks.panel' } as const

export const colours = ['Grey', 'Red', 'Yellow', 'Green', 'Blue', 'Purple'] as const
export type Colour = (typeof colours)[number]
export const colourNames = { Grey: 'blocks.grey', Red: 'blocks.red', Yellow: 'blocks.yellow', Green: 'blocks.green', Blue: 'blocks.blue', Purple: 'blocks.purple' } as const
/** The colour of a status. One that we don't know is grey. */
export const colourOf = (attrs: Attrs | undefined): Colour => colours.find((c) => c.toLowerCase() === setting(attrs, 'colour').toLowerCase()) ?? 'Grey'

const settings = (attrs: Attrs | undefined): Setting[] => (Array.isArray(attrs?.parameters) ? (attrs.parameters as Setting[]) : [])
/** A setting of a macro, or nothing. */
export const setting = (attrs: Attrs | undefined, name: string) => settings(attrs).find((p) => p.name === name)?.value ?? ''
/** The same macro with another setting. Without a value it goes back to what is usual. */
export function withSetting(attrs: Attrs, name: string, value: string): Attrs {
  if (setting(attrs, name) === value) return attrs
  const { parameters: _, ...rest } = attrs
  const all = settings(attrs)
  const own = value ? [{ name, value }] : []
  const at = all.findIndex((p) => p.name === name)
  const now = at < 0 ? [...all, ...own] : [...all.slice(0, at), ...own, ...all.slice(at + 1)]
  return { ...rest, ...(now.length && { parameters: now }) }
}

/** The columns of a layout, by its type. */
export const layouts = { single: 1, two_equal: 2, two_left_sidebar: 2, two_right_sidebar: 2, three_equal: 3, three_with_sidebars: 3 } as const
export type Layout = keyof typeof layouts
export const layoutNames = {
  single: 'blocks.columns1', two_equal: 'blocks.columns2', two_left_sidebar: 'blocks.columnsStart', two_right_sidebar: 'blocks.columnsEnd', three_equal: 'blocks.columns3', three_with_sidebars: 'blocks.columnsBoth',
} as const

export interface Heading { id: string; level: number; text: string }
/** The name of a heading in an address. */
export const addressOf = (text: string) => 'h-' + text.trim().toLowerCase().replace(/[^\p{L}\p{M}\p{N}]+/gu, '-').replace(/^-|-$/g, '').slice(0, 80)
/** The headings of a page in order, each with a name for its address. */
export function headingsOf(doc: Doc): Map<Node, Heading> {
  const found = new Map<Node, Heading>()
  const used = new Set<string>()
  const look = (node: Node) => {
    if (isHidden(node)) return
    if (node.type !== 'heading') return void node.content?.forEach(look)
    const text = allText(node).trim()
    if (!text) return
    const name = addressOf(text)
    let id = name
    for (let n = 2; used.has(id); n++) id = `${name}-${n}`
    used.add(id)
    found.set(node, { id, level: Math.min(6, Math.max(1, Number(node.attrs?.level) || 1)), text })
  }
  doc.content.forEach(look)
  return found
}
export interface Entry { heading: Heading; below: Entry[] }
/** The headings between two levels, each with those below it. */
export function outline(headings: Iterable<Heading>, from: number, to: number): Entry[] {
  const top: Entry[] = []
  const open: Entry[] = []
  for (const heading of headings) {
    if (heading.level < from || heading.level > to) continue
    while (open.length && open.at(-1)!.heading.level >= heading.level) open.pop()
    const entry = { heading, below: [] }
    ;(open.at(-1)?.below ?? top).push(entry)
    open.push(entry)
  }
  return top
}
/** The levels that a table of contents has. */
export const levelsOf = (attrs: Attrs | undefined): [number, number] => [Number(setting(attrs, 'minLevel')) || 1, Number(setting(attrs, 'maxLevel')) || 6]
