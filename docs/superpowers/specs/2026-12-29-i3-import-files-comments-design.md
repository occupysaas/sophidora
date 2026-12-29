# I3: Import files and comments

Status: built (2026-12-29). The maintainer asked for the work to go ahead without separate
approvals, so this page is both spec and plan.

## Goal

`sophidora import` also brings the files on pages with their versions, and the comments on pages and on their text.
Both arrive in the transaction of their space, so a space is still there whole or not at all.

## Files

| In the export | Here |
|---|---|
| A version that is listed but missing, or damaged in the zip file | Left out, and the report names it. The rest of the space arrives |
| Only older versions are there | The newest of them is the file |
| No version is there | No file. The page shows its name |
| Two files with one name on a page | The second gets a number |
| Larger than the server allows for uploads | Imported all the same |

`-versions` counts for files as it does for pages.

## Comments

- The newest text, with who began the comment, and the dates of its beginning and its last change.
- A reply to something that isn't there, or in the end to itself, stands by itself.
- A comment is about a text if it has the properties for that. Their names are in the [observations](../../compat/observations/2026-12-29-xml-export.md).
  The text has the same marker in the page. If the newest version doesn't have it, the comment is in the list only.
- Resolved and reopened ones stay that, with who did it. The date of that isn't read.

## Not checked

A real export. How comments look in one is put together from public documentation, and all test files are made up. That is for I7.
