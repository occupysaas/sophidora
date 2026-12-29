# P3: Versions, drafts and conflicts

Status: built (2026-12-28). The maintainer asked for the work to go ahead without separate
approvals, so this page is both spec and plan.

## Goal

Nobody loses text: every published change can be found, compared and brought back, and what someone is still writing is kept for them.

## Versions

P2 already stores every version whole. This item shows them.

- **The list** has author, time and note, 25 at a time, without the texts. A program can ask for the texts.
- **Restoring** publishes the old text and title as a new version, with the note "Restored version 3". The versions since then stay.
  If another page has the old title by now, the page keeps the title it has.
- A page in the trash keeps its history but can't be restored to an old version there.

## Drafts

- **One for each person and page,** on the server, so it survives a closed browser and is there on another computer.
- **Only its author sees it.** Administrators don't either.
- **It says which version it was started from.** Saving it works also after someone else published.
- **It goes** when its author publishes or throws it away, or when the page is deleted for good. It doesn't expire.

## Conflicts

Publishing names the version that the text was made from. If that isn't the newest, the answer is 409 and nothing changes:
the other text is published, and one's own is still in the draft. To publish anyway, name the newest version, after looking at what it has.

## Comparing

The browser compares, in `web/src/history/compare.ts`. The server doesn't have to do more than send two documents.

| Approach | Why (not) |
|---|---|
| **Line by line, then the words of a changed line** | Chosen. Easy to read, also for tables, and never needs the page's HTML. |
| Marking changes in the page as it looks | Nicer, but overlapping changes in tables and lists are hard to get right. Can come later. |
| Comparing storage format as text | Shows tags, which most people don't know. |

A line is a paragraph, heading, table row or something like a picture. Changed formatting counts as a change, and the line says so.
Two versions that have almost nothing in common show as removed and added, so that comparing them can't hold up the browser.

## In the app

**History** in a page's menu opens a large dialog: the versions, and next to them what changed since the one before. Any other version can be chosen
to compare with. A second tab shows the page as it was.

## Left to others

- Writing, saving drafts while writing, and the message about a conflict in the app: E1.
- Pages that were never published: not planned. A new page is published when it is created.
- Editing together live: not in 0.1.0.
