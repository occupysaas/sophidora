# E3: Panels, sections and other blocks

Status: built (2026-12-29). The maintainer asked for the work to go ahead without separate
approvals, so this page is both spec and plan.

## Goal

People add panels, expandable sections, statuses, columns, a table of contents and a list of child pages, and pages
that already have them show them.

## Which blocks

The brief asks which ones the importer needs most. These are the ones that the public documentation describes and that
stand for something a reader sees. All are in the [observations](../../compat/observations/2026-12-28-storage-format.md):

| Block | In the page |
|---|---|
| Information, tip, note, warning, panel | The macros `info`, `tip`, `note`, `warning`, `panel`, with `title` |
| Expandable section | The macro `expand`, with `title` |
| Status | The macro `status`, with `title` and `colour` |
| Table of contents | The macro `toc`, with `minLevel` and `maxLevel` |
| Pages below this one | The macro `children` |
| Columns | `ac:layout` with one section. The macros `section` and `column` are shown, too |

`info`, `tip`, `warning` and the colour purple aren't in the observations. If a name is wrong, such a macro is shown as
an unknown one, and nothing is lost.

## One way to store them

They stay macros in the document, as decision 5 says. So nothing has to be converted, and settings that we don't use are
kept. A block is only a way to show and change a macro.

## Editor

- "Add block" lists those that can be where the cursor is. Comments don't have columns, contents or child pages.
- A new block takes the place of an empty line or goes below the current one. After it there is always a line.
- A slim line names the block around the cursor, with buttons to change and delete it. The settings open below it. They
  would cover the text on a phone if they were always there.
- With fewer columns, the text of those that go moves to the last one.
- The language of a code block can be chosen in the same way.

## Page

- Headings have addresses, and the table of contents links to them. Only the page itself has them, not a comment or an
  old version that is shown over it.
- The child pages are asked for when the page is shown, so only those that someone may see are there.
- Search finds the titles of blocks and the texts of statuses.

## Tests

Settings, headings and each command. In the browser: a page with all blocks, and adding and changing some, in three
languages, light and dark, on desktop and phone, with checks for contrast.
