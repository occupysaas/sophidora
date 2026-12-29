# A2: Page restrictions

Status: built (2026-12-29). The maintainer asked for the work to go ahead without separate
approvals, so this page is both spec and plan.

## Goal

A page can be only for some people, inside a space that is open to more.

## Three states

| State | |
|---|---|
| none | Whoever may in the space |
| edit | Only the people and groups in the list may change the page |
| view | Only they may see it, and each may edit or not |

- A restriction only takes away. The people in the list also need the right in the space.
- The owner of the page and whoever administers the space always have access.
- The state is stored apart from the list. So a page stays closed when the last group in its list is deleted, and I4 can import a restricted page whose people have no match.
- Whoever may edit a page may change its restriction, but not so that they couldn't edit it any more.

## Passing down

Hiding a page hides everything below it. Below it, further restrictions can only take away more.
So the open question of what someone sees when a parent is hidden and a child is not has a simple answer: it can't happen.
Editing isn't passed down.

- **Moving** a page out from under a hidden one opens it, and moving it below one hides it.
- **Deleting** moves the pages below up a level, which would open them. So it is refused until they were moved or the restriction is gone. Pages that are in the trash already are then only for their owner and administrators.
- **Copying** copies the restriction, and leaves out pages that the person can't see.

## The rule

`access.VisiblePage` is the condition for every query that reads pages. It uses the function `hidden_pages(viewer)` in the database.
Search, files, comments and notifications must use it too, when they are built.

| Way | |
|---|---|
| Walk up from each page | Fast for one page, slow for lists and search |
| Store on each page what hides it | Fastest. Each move has to keep it right, and a mistake opens pages |
| **Walk down from the pages that are closed to someone** | One rule for all, and nothing to keep right |

With 60,000 pages, of which 21,000 were hidden from someone by one restriction, reading a page took them 41 ms. For the owner it took under 1 ms.
With 10,000 restricted pages it was 0.3 s. If someone gets there, storing it is the next step.

`TestEveryOperationChecksRestrictions` tries every operation on a page on a hidden one, below one, and on one that someone may only see. Its list is checked against the API contract.

## Left to others

- Confluence's own operations for restrictions: C1. Taking them over from an export: I4.
