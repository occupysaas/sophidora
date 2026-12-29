# P5: Trash and archive

Status: built (2026-12-29). The maintainer asked for the work to go ahead without separate
approvals, so this page is both spec and plan.

## Goal

A deleted page can come back, with the pages below it. Pages that nobody needs every day leave the tree, but stay
readable.

## Trash and archive

| | Trash | Archive |
|---|---|---|
| In the tree | No | No |
| Links to it | Lead nowhere | Still work |
| Search | Never | If "Search archived pages too" is chosen |
| Changes, comments, files | No | No |
| Can be deleted for good | Yes, by the owner or who administers the space | It goes to the trash first |

The question before either asks whether the pages below go too. Without that they move up, as before. What is below an
archived page is archived with it, so it always goes along to the trash.

## Coming back

- What went together has the same time, and comes back together. What went before stays.
- The page goes below the nearest page above it that is there, or to the top of the space.
- What was archived before it went to the trash is archived again.
- If another page has the title by now, it gets a number, as a new version.

## Access

- Someone can only take pages along that they can see and change. Otherwise it is refused, and says that there are
  such pages.
- If only some people may see a page, those below it are hidden by it. So one of them can't come back alone while that
  page is gone. If that page is deleted for good, what stays in the trash is only for its owner and administrators.
- The home page of a space can't go, also not with a page above it.

## Storage

`pages` has `removed_at`, `removed_by` and `removed_from`. There is no list of what belongs together: it is found by the
time and the tree.

## Tests

On the server: together and apart, from the middle, archive to trash and back, titles, hidden pages, the home page and
who may delete for good. In the browser: both ways, coming back and deleting, in three languages, light and dark, on
desktop and phone.
