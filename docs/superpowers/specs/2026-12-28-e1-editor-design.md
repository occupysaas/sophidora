# E1: Page view and editor

Status: built (2026-12-28). The maintainer asked for the work to go ahead without separate
approvals, so this page is both spec and plan.

## Goal

People write pages in the app. Editing one part of a page never changes or loses another, also when it has content that we don't know.

## Approach

**Gidora's editor (ProseMirror), adapted.** The [page format](2026-12-28-f3-page-format-study-design.md) was chosen for it.
Sharing one package between both was the other way. The two differ in what they must keep, so for now it is a copy, named in `NOTICE`.

| Same as in Gidora | Different here |
|---|---|
| Toolbar, keys, typing `# `, `- `, `**bold**` and so on | Task lists, dividers, undo and redo in the toolbar |
| Links, pasting an address | Links to pages of the wiki are kept, and can be removed |
| Unknown content is carried along | Macros with text and layouts can be written in. Their settings are kept |
| | Empty lines at the end are kept. Text without a paragraph stays without one |
| | No mentions (E5), no pictures (P4), and tables only have their text edited (E2) |

## Nothing else changes

`web/e2e/edit.spec.ts` opens each sample of the converter in the editor, types a word, publishes, and compares the storage format.
Only that word may be new. A page that couldn't be read, and is kept whole, can't be edited in the app.

## Writing and publishing

- **The editor is a large dialog** over the page. A new page opens in it.
- **The draft is saved** two seconds after a change, and when the dialog closes. If that fails, it says so, tries again, and asks before it closes.
- **A page says that you have a draft of it,** and editing goes on with it. It can be discarded.
- **If someone else published first,** nothing is published. A dialog shows what they changed. One can go on writing, or publish one's own.
  Theirs then stays in the history.

## Pasting

Text from web pages, Word and Google Docs keeps headings, lists, tables, links, bold and italic. Colors and fonts are left out.
Characters that a page can't have are removed. Pictures at a web address become pictures of the page. Those inside the clipboard can't be added before P4, and the editor says so.

## Direction

Each line takes its direction from its first letter. Lists, quotes and tables take it from the first letter in them.
`dir="auto"` can't do that, because it skips lines that have a `dir` of their own. Pages from P2 had this wrong, so Hebrew lists and tables ran from left to right.

## Left to others

- Pictures: P4. Until then a placeholder with their name is shown.
- Rows and columns: E2. Panels and sections with their own look: E3. Finding a page to link to: E5.
