# I5: Convert common macros

Status: built (2026-12-29). The maintainer asked for the work to go ahead without separate
approvals, so this page is both spec and plan.

## Goal

Pages from Confluence show what their common built-in macros stand for. The others are named, with their text and
settings.

## Converting nothing

As decisions 5 and 54 say, macros stay macros in the document, and a page shows them as our blocks. So an import has
nothing to change, pages written through the API profit too, and whatever we don't show yet can be shown later without
importing again. That is why there is no package `internal/confluence/macros`.

## Which macros

The brief wants them ranked by reports from real exports. There are none yet, so these are the documented ones that show
content of the wiki itself. I7 can correct the list with a real report. See the
[observations](../../compat/observations/2026-12-29-macros.md).

| Macro | On the page |
|---|---|
| `include`, `excerpt-include` | The text of the other page, or its excerpt |
| `excerpt`, `details` | Their text, or nothing if they are hidden |
| `noformat` | The text as it was typed |
| `attachments`, `gallery` | The files of the page, or its pictures |
| `viewpdf`, `viewdoc`, `viewxls`, `viewppt`, `view-file`, `multimedia` | A link to the file |
| `anchor` | Nothing, but links lead there |
| `widget` | A link. Nothing of another site is loaded |
| `children` of another page | The pages below that one |

E3 did panels, sections, statuses and the table of contents.

## Included pages

- The page that a macro names is a link like any other: it follows a new title, and counts for "Pages that link here".
- The browser asks for the included page by itself, so the reader sees only what they may see. If they can't, it says
  the same as for a page that isn't there.
- Pages that an included page includes are links. So no page can include itself forever.

## Report

`check-export` and the import page list the macros that are shown apart from those that aren't yet.

## Tests

Which page a macro names and how it is renamed, access to included pages, unsafe addresses, hidden text, anchors. In the
browser: a page with all of them, and editing it without losing any, in three languages, light and dark, on desktop
and phone.
