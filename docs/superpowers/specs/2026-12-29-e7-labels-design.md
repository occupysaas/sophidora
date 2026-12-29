# E7: Labels

Status: built (2026-12-29). The maintainer asked for the work to go ahead without separate
approvals, so this page is both spec and plan.

## Goal

People put labels on pages, and find all pages that have one. Imported pages keep theirs.

## What a label is

- Up to 255 characters, in small letters. It can't have spaces, control characters, commas or colons.
- Confluence's help allows only `_` and `-` as special characters. We allow others too, so that nothing in an export has
  to be left out for them. In an export, and in what someone types, a hyphen replaces what a label can't have.
- A page has up to 100. An import doesn't count.

## In the app

- The labels are below the page's title. Each leads to the search, with all pages that have it.
- Whoever can edit the page can change them, in a dialog that suggests labels in use. It sends only what changed, so two
  people don't undo each other's labels.
- Changing labels makes no new version and no notification.
- The search has a field for a label, with or without words. Files aren't found by the label of their page.
- A copy of a page has its labels.

## Access

Labels are only listed and counted for pages that the person can see. Pages in the trash or the archive don't count.

## Import

Labels for everyone and for teams arrive as labels. Personal ones, and those of anything but pages, are left out. The
report counts them.

## Storage

`page_labels` has a page and a name. There is no table of labels: one is there as long as a page has it.

## Tests

On the server: what is allowed, the limit, lists and search with several parts, hidden pages, copies, the archive and an
import. In the browser: adding a new and a known label, removing one and finding pages, in three languages, light and
dark, on desktop and phone.
