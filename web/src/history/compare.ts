import type { Schemas } from '../api/client'
import { resourceOf } from '../links/links'

type Node = Schemas['DocumentNode']
type Document = Schemas['Document']

/** One line of a page: a paragraph, a table row, a picture and so on. `key` has
 * everything about it, also formatting and what it is inside of. */
interface Line { key: string; kind: string; text: string }
export interface Piece { type: 'same' | 'added' | 'removed'; text: string }
/** A changed line has pieces. `formatting` says that its words are the same. */
export type Change = { type: 'same' | 'added' | 'removed'; text: string } | { type: 'changed'; pieces: Piece[]; formatting: boolean }

const single = new Set(['paragraph', 'heading', 'codeBlock', 'rule', 'storage', 'tableRow'])

/** The page, file or person that a link or picture names. */
function target(node: Node): string {
  const { name, attrs = {} } = resourceOf(node)
  if (name === 'ri:user') return `@${String(node.attrs?.toName || '?')}`
  return attrs['ri:content-title'] || attrs['ri:filename'] || attrs['ri:value'] || attrs['ri:space-key'] || String(node.attrs?.anchor || '')
}

function words(node: Node): string {
  if (node.text !== undefined) return node.text
  if (node.type === 'hardBreak') return ' '
  const inner = (node.content ?? []).map(words).join(node.type === 'tableRow' ? ' | ' : '')
  if (inner || node.type === 'tableCell' || node.type === 'tableHeader') return inner
  if (['paragraph', 'heading', 'codeBlock', 'tableRow'].includes(node.type)) return ''
  const named = target(node)
  if (node.type === 'resourceLink' && named) return named
  // What has no words of its own, such as a picture or a macro.
  const { name, alt, source, body, parameters } = node.attrs ?? {}
  const settings = Array.isArray(parameters) ? parameters.map((p: { name?: string; value?: string; source?: string }) => `${p.name}: ${p.value ?? p.source ?? ''}`) : []
  return `[${[alt || name || named || node.type, ...settings, body ?? source].filter(Boolean).join(' ')}]`
}

/** A comment on a text is no change of it. Its mark also splits the text in two. */
function withoutComments(node: Node): Node {
  const content: Node[] = []
  for (const child of node.content ?? []) {
    const marks = child.marks?.filter((m) => m.type !== 'comment')
    const own = { ...withoutComments(child), marks: marks?.length ? marks : undefined }
    const last = content.at(-1)
    if (own.type === 'text' && last?.type === 'text' && JSON.stringify(last.marks) === JSON.stringify(own.marks)) last.text = `${last.text}${own.text}`
    else content.push(own)
  }
  return { ...node, ...(node.content && { content }) }
}

function lines(nodes: Node[], around = ''): Line[] {
  return nodes.flatMap((node) => {
    const { content, ...own } = node
    if (single.has(node.type) || !content?.length) return [{ key: around + JSON.stringify(withoutComments(node)), kind: node.type, text: words(node) }]
    return lines(content, around + JSON.stringify(own))
  })
}

/** Which of `a` and `b` stay, in order. Above `most` steps nothing in the
 * middle does: a huge rewrite then shows as removed and added. */
function common(a: string[], b: string[], most = 4_000_000): [number, number][] {
  let start = 0
  while (start < a.length && start < b.length && a[start] === b[start]) start++
  let end = 0
  while (end < a.length - start && end < b.length - start && a[a.length - 1 - end] === b[b.length - 1 - end]) end++
  const [n, m] = [a.length - start - end, b.length - start - end]
  const pairs: [number, number][] = Array.from({ length: start }, (_, i) => [i, i])
  if (n * m > 0 && n * m <= most) {
    // best[i][j] is the most that a from i and b from j have in common.
    const best = new Uint32Array((n + 1) * (m + 1))
    const at = (i: number, j: number) => i * (m + 1) + j
    for (let i = n - 1; i >= 0; i--) {
      for (let j = m - 1; j >= 0; j--) best[at(i, j)] = a[start + i] === b[start + j] ? best[at(i + 1, j + 1)]! + 1 : Math.max(best[at(i + 1, j)]!, best[at(i, j + 1)]!)
    }
    for (let i = 0, j = 0; i < n && j < m; ) {
      if (a[start + i] === b[start + j]) pairs.push([start + i++, start + j++])
      else if (best[at(i + 1, j)]! >= best[at(i, j + 1)]!) i++
      else j++
    }
  }
  for (let i = end; i > 0; i--) pairs.push([a.length - i, b.length - i])
  return pairs
}

/** Goes through both lists, with what is only in one of them between the pairs. */
function* gaps(pairs: [number, number][], n: number, m: number) {
  let [i, j] = [0, 0]
  for (const [x, y] of [...pairs, [n, m] as const]) {
    yield { removed: [i, x] as const, added: [j, y] as const, same: x < n ? x : undefined }
    ;[i, j] = [x + 1, y + 1]
  }
}

function pieces(before: string, after: string): Piece[] {
  const [a, b] = [before, after].map((text) => text.split(/(\s+)/).filter(Boolean)) as [string[], string[]]
  const out: Piece[] = []
  const add = (type: Piece['type'], text: string) => {
    if (!text) return
    if (out.at(-1)?.type === type) out.at(-1)!.text += text
    else out.push({ type, text })
  }
  for (const { removed, added, same } of gaps(common(a, b, 1_000_000), a.length, b.length)) {
    add('removed', a.slice(...removed).join(''))
    add('added', b.slice(...added).join(''))
    if (same !== undefined) add('same', a[same]!)
  }
  return out
}

/** The part of the words that stayed, from 0 to 1. */
function likeness(all: Piece[]) {
  const size = (type: Piece['type']) => all.filter((p) => p.type === type).reduce((sum, p) => sum + p.text.trim().length, 0)
  return size('same') / Math.max(1, size('same') + Math.max(size('added'), size('removed')))
}

/** What changed from one version of a page to another, line by line. */
export function compare(before: Document, after: Document): Change[] {
  const [a, b] = [lines(before.content), lines(after.content)]
  const out: Change[] = []
  for (const { removed, added, same } of gaps(common(a.map((l) => l.key), b.map((l) => l.key)), a.length, b.length)) {
    const [old, now] = [a.slice(...removed), b.slice(...added)]
    let next = 0
    for (const line of old) {
      // The same line, rewritten: only its words are marked then.
      let found: Piece[] | undefined
      // Not all of them, or a rewritten page would take forever.
      const at = now.slice(next, next + 10).findIndex((other) => {
        if (other.kind !== line.kind) return false
        const all = pieces(line.text, other.text)
        if (line.text !== other.text && likeness(all) < 0.4) return false
        found = all
        return true
      })
      if (!found) {
        out.push({ type: 'removed', text: line.text })
        continue
      }
      for (const other of now.slice(next, next + at)) out.push({ type: 'added', text: other.text })
      out.push({ type: 'changed', pieces: found, formatting: line.text === now[next + at]!.text })
      next += at + 1
    }
    for (const line of now.slice(next)) out.push({ type: 'added', text: line.text })
    if (same !== undefined) out.push({ type: 'same', text: a[same]!.text })
  }
  return out
}

/** Leaves out what stayed, except one line around each change. A number says
 * how many lines are left out there. */
export function shorten(changes: Change[]): (Change | number)[] {
  const near = (i: number) => [i - 1, i, i + 1].some((n) => changes[n] && changes[n].type !== 'same')
  const out: (Change | number)[] = []
  changes.forEach((change, i) => {
    if (near(i)) out.push(change)
    else if (typeof out.at(-1) === 'number') (out[out.length - 1] as number)++
    else out.push(1)
  })
  return out
}
