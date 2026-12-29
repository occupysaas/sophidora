# E2: Tables

Status: built (2026-12-29). The maintainer asked for the work to go ahead without separate
approvals, so this page is both spec and plan.

## Goal

People make and change tables in the editor: rows, columns, merged cells, headers and column widths. Tables that are
wider than the page scroll by themselves.

## Package or our own

| Way | For | Against |
|---|---|---|
| **`prosemirror-tables`** | By the authors of the editor. Handles merged cells, selecting and pasting cells. MIT, no other packages | Its column dragging only works from left to right |
| Our own | Only what we need | Much work on merged cells, which are easy to get wrong |

We use the package for the cells, and drag columns ourselves.

## Tools

"Add table" makes three rows and columns with a header row. While the cursor is in a table, three menus appear:

- **Rows:** add above or below, move up or down, first row as a header, delete.
- **Columns:** add before or after, move, set the width, first column as a header, delete.
- **Cells and table:** merge, split, delete the table.

A menu only has what is possible at the moment. Tab and Shift+Tab go from cell to cell. Several cells are selected with
the mouse or with Shift and the arrow keys.

## Widths

- A page has them in the `colgroup` of the table. The editor has them in the cells, where the commands move them along.
- When saving, the page's own `colgroup` is written back unless a width or the number of columns changed.
- They are set in a field, from 48 to 2000 pixels, or by dragging the edge of a column. Empty means as wide as the text needs.
- A page also shows widths in percent.

## Safety

- A table that is too large for the editor stays as it is, like other content that the editor doesn't know.
- When someone changes a table in which rows have different lengths, the missing cells are added.

## Tests

Each command on a table, with merged cells and widths. In the browser: making a table in three languages, light and
dark, on desktop and phone, and dragging columns in both directions of text.
