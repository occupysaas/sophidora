import type { Schemas } from '../api/client'
import type { Doc, Node } from '../richtext/doc'

export type Comment = Schemas['Comment']
export type Thread = Schemas['CommentThread']
/** What someone is writing: a new comment, a reply, or another text for one. */
export type Draft = { kind: Comment['kind']; selection?: Schemas['TextSelection']; replyTo?: Comment; change?: Comment }

const holders = new Set(['paragraph', 'heading', 'hardBreak', 'blockquote', 'codeBlock', 'bulletList', 'orderedList', 'listItem', 'taskList', 'taskItem'])
const blank = (node: Node): boolean => (node.type === 'text' ? !node.text?.trim() : holders.has(node.type) && (node.content ?? []).every(blank))
/** Whether there is nothing to see in it. The server refuses that. */
export const isEmpty = (doc: Doc) => doc.content.every(blank)
