// Usage: node edit.ts TEXT < documents.json
// Opens each document in Gidora's editor model, types TEXT at the start of the
// first paragraph and saves it, as someone would in the browser.
import { readFileSync } from 'node:fs'
import { EditorState } from 'prosemirror-state'
import type { Doc } from './doc.ts'
import { fromEditor, toEditor } from './schema.ts'

const text = process.argv[2]!
const docs = JSON.parse(readFileSync(0, 'utf8')) as Record<string, Doc>
const saved: Record<string, object> = {}
for (const [name, doc] of Object.entries(docs)) {
  const opened = toEditor(doc)
  if (!opened) {
    saved[name] = { doc: null, typed: false }
    continue
  }
  const state = EditorState.create({ doc: opened })
  let at: number | undefined
  opened.descendants((node, pos) => {
    if (at === undefined && node.type.name === 'paragraph') at = pos + 1
    return at === undefined
  })
  const after = at === undefined ? state.doc : state.apply(state.tr.insertText(text, at)).doc
  saved[name] = { doc: fromEditor(after), typed: at !== undefined }
}
console.log(JSON.stringify(saved))
