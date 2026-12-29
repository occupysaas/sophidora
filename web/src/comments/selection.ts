import type { Schemas } from '../api/client'
import type { Doc, Node } from '../richtext/doc'

// Finds the text that someone selected on a page, in the way that the server
// counts it: within one line, where what isn't text is one character.

const other = '\ufffc'

/** The paragraphs and headings of a page, in order. */
export function linesOf(doc: Doc): Node[] {
  const lines: Node[] = []
  const look = (node: Node) => {
    if (node.type === 'paragraph' || node.type === 'heading') lines.push(node)
    else node.content?.forEach(look)
  }
  doc.content.forEach(look)
  return lines
}
const textIn = (nodes: Node[]) => nodes.map((n) => (n.type === 'text' ? n.text : n.type === 'hardBreak' ? '\n' : other)).join('')
const textOf = (line: Node) => textIn(line.content ?? [])
/** For `data-piece`, on what the page shows instead of these nodes. */
export const lengthOf = (nodes: Node[]) => String(textIn(nodes).length)

/** Where `text` is in `line`, also where it overlaps itself. */
function find(line: string, text: string) {
  const found: number[] = []
  for (let at = line.indexOf(text); at >= 0; at = line.indexOf(text, at + 1)) found.push(at)
  return found
}

/** The part of a line from one place to another, or undefined if it is only space. */
export function selected(doc: Doc, number: number, from: number, to: number): Schemas['TextSelection'] | undefined {
  const lines = linesOf(doc).map(textOf)
  const line = lines[number]
  if (line === undefined) return
  while (from < to && /\s/.test(line[from]!)) from++
  while (from < to && /\s/.test(line[to - 1]!)) to--
  const text = line.slice(from, to)
  if (!text) return
  const before = lines.slice(0, number).reduce((sum, l) => sum + find(l, text).length, 0)
  return { text, index: before + find(line, text).indexOf(from), count: before + lines.slice(number).reduce((sum, l) => sum + find(l, text).length, 0) }
}

/** How much text a part of the page has. */
function length(nodes: Iterable<globalThis.Node>): number {
  let sum = 0
  for (const node of nodes) {
    if (node instanceof Text) sum += node.length
    else if (node instanceof Element) sum += node.matches('br, [data-piece]') ? Number(node.getAttribute('data-piece')) || 1 : length(node.childNodes)
  }
  return sum
}
const lineOf = (node: globalThis.Node) => (node instanceof Element ? node : node.parentElement)?.closest<HTMLElement>('[data-line]')

/** What is selected below `root`, which shows `doc`, if it is within one line. */
export function selectionIn(root: HTMLElement, doc: Doc): Schemas['TextSelection'] | undefined {
  const selection = getSelection()
  if (!selection?.rangeCount || selection.isCollapsed) return
  const range = selection.getRangeAt(0)
  const line = lineOf(range.startContainer)
  if (!line || !root.contains(line)) return
  const to = (node: globalThis.Node, offset: number) => {
    const part = document.createRange()
    part.setStart(line, 0)
    part.setEnd(node, offset)
    return length(part.cloneContents().childNodes)
  }
  const from = to(range.startContainer, range.startOffset)
  let end: number
  if (lineOf(range.endContainer) === line) end = to(range.endContainer, range.endOffset)
  else {
    // Three clicks select a line up to the start of the next one.
    const rest = document.createRange()
    rest.setStartAfter(line)
    rest.setEnd(range.endContainer, range.endOffset)
    if (rest.toString().trim()) return
    end = to(line, line.childNodes.length)
  }
  return selected(doc, Number(line.dataset.line), from, end)
}
