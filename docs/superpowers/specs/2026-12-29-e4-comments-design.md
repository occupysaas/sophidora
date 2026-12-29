# E4: Comments on pages and on text

Status: built (2026-12-29). The maintainer asked for the work to go ahead without separate
approvals, so this page is both spec and plan.

## Goal

People talk about a page where it is, and a comment on a text stays with that text while the page changes.

## Approaches

| | For | Against |
|---|---|---|
| **A mark in the document** (chosen) | It moves with its text in the editor by itself. Storage format has an element for it, so imports and programs fit | Every place that handles documents has to know it |
| The position, stored with the comment | The document stays as it is | Each edit has to move every position, also edits by programs |
| Only the selected text, searched each time | Simple | Wrong as soon as the same words are there twice |

## Storage

- `comments` has comments and replies. A reply knows the comment that it answers and the first one of its thread. Only a first comment on a text has a marker, the text it was about, and a resolution.
- In the document, the text has a mark of type `comment` with the marker as `ref`. In storage format that is `ac:inline-comment-marker`.
- Adding or deleting a comment changes the newest version in place. There is no new version, and history doesn't show it as a change.

## Keeping the place

When a page gets a new text, `KeepMarks` looks for marks that it lacks. A draft from before the comment has none, and neither has the text of a program that doesn't know them, or an old version that is restored.

1. If a line with the same text is there, the mark goes to the same place in it.
2. Otherwise, if the text of the comment is there exactly once, it goes there.
3. Otherwise the comment has lost its text (`anchored` is false, `dangling` in the API). It stays in the list.

Restoring an old version that still has the mark connects the comment again. Typing the same words again doesn't: they can mean something else.

## Finding a selected text

A program sends the text, how often it is on the page, and which one it is. The server counts within each paragraph and heading, not in code. A line break is `\n`, and a picture or anything else without text is U+FFFC. If the count is different, the page has changed, and the server refuses. The web app counts in the same way.

## Who may do what

- Reading: whoever can see the page.
- Commenting, replying and resolving: whoever also has the right to comment in the space. A restriction for editing doesn't matter.
- Changing: only the author.
- Deleting: the author if there are no replies, and always the owner of the page and administrators of the space.
- Nothing changes on a page in the trash.

## In the interface

- Under each page, one tab has the comments on the page and one those on its text, open or resolved, newest first, 25 at a time with up to 20 replies each.
- Selecting text shows a button "Comment" below it. Open comments are highlighted, and a click opens the thread in a dialog. Its address has `?comment=`, so it can be sent to someone.
- Comments are written in a dialog with the page's editor. Only people who can edit the page can add files there, since files belong to the page.

## Checked

- Rights on every operation, also by the number of a comment on a hidden page.
- Marks through edits, drafts from before, restored versions, links and formatting, and a fuzz test that no page loses anything.
- In a browser, on a desktop and a phone: writing, replying, changing, resolving and deleting, and a text comment while the page is edited.

Not checked: comments in a real export from Confluence.
