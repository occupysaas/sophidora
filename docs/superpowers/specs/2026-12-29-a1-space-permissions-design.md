# A1: Space permissions

Status: built (2026-12-29). The maintainer asked for the work to go ahead without separate
approvals, so this page is both spec and plan.

## Goal

Whoever is responsible for a space decides who sees it and who may change it. Nobody else learns that it exists.

It comes before the import (I2), because imported pages that only some people may see would otherwise be open to everyone.

## Rights

View, add pages, edit pages, delete pages, comment, administer. A space gives them to a person, a group, or everyone who is signed in.

- Rights add up: someone has what they, their groups and everyone have together. Nothing takes a right away.
- Any right includes viewing. Administering includes all others, and changing the space and its permissions.
- The owner of the space and administrators of the site may always do everything, so nobody can lock a space for good.
- A new space is open to everyone, except for administering. A box in the dialog makes it private. Spaces from before stay open.

## One rule

The function `spaces_allowing(viewer, right)` in the database gives the spaces in which someone has a right. Lists, single pages and changes all use it.
Checking in Go was the other way. Lists would then need a second version of the rule in SQL, and the two could differ.

| Someone | gets |
|---|---|
| can't see the space | the same answer as for one that doesn't exist |
| sees it, but may not do this | 403 |

`TestEveryOperationChecksRights` tries every operation on a space or page as an outsider, with all rights but the needed one, and with it.
It reads the API contract, and fails if a new operation isn't in it.

## Pages

- Permissions are a large dialog of the space. Adding and changing one is a small dialog in it.
- Groups are a page for administrators. A group opens in a large dialog with its members.
- Buttons that wouldn't work aren't shown. The server decides.

## Also changed

- Only the owner of a page, or whoever administers the space, can give the page another owner. Before, anyone could make themselves its owner and then delete it for good.

## Left to others

- Restrictions of single pages: A2. Comments use their right in E4.
- Confluence's own operations for permissions: C1. Taking them over from an export: I4.
