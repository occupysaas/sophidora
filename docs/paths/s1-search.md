# S1: Text search

Issue: [#19](https://github.com/occupysaas/sophidora/issues/19)

- **Area:** Search and notifications
- **Size:** Large
- **Needs:** [P2](p2-pages-tree.md), [A2](a2-page-restrictions.md)
- **For 0.1.0:** yes
- **Unblocks:** [S2](s2-query-language.md), [R2](r2-security-review.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Search titles, text, labels and file names, limited to what the person may see.
- Filters for space, author and date, with matching words shown.

## Out of scope

- Text inside files.
- A query language (S2).

## Code areas

- `internal/search`
- `web/src/search`

## Decisions needed

- Ranking, and how languages without spaces are searched.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Spec: run `superpowers:brainstorming` and settle the decisions above in `docs/superpowers/specs/YYYY-MM-DD-s1-search-design.md`.
3. Plan: run `superpowers:writing-plans` on the approved spec and save `docs/superpowers/plans/YYYY-MM-DD-s1-search.md`.
4. Build it as [Working with agents](../agents.md) describes.
5. Branch: `s1-search`. The pull request says `Closes #19`.
