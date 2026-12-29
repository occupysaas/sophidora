# I2: Import spaces, pages and history

Issue: [#25](https://github.com/occupysaas/sophidora/issues/25)

- **Area:** Confluence import
- **Size:** Large
- **Needs:** [I1](i1-read-export.md), [P3](p3-versions-drafts.md)
- **For 0.1.0:** yes
- **Unblocks:** [I3](i3-import-files-comments.md), [I4](i4-import-people-permissions.md), [I5](i5-import-macros.md), [I6](i6-import-page.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Copy spaces, the tree, versions, authors and dates.
- Run again after a failure without making duplicates.
- Keep content that has no equivalent, and list it in the report.

## Out of scope

- Files and comments (I3).
- People and permissions (I4).

## Code areas

- `internal/confluence`

## Decisions needed

- How much history to bring by default.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Spec: run `superpowers:brainstorming` and settle the decisions above in `docs/superpowers/specs/YYYY-MM-DD-i2-import-pages-design.md`.
3. Plan: run `superpowers:writing-plans` on the approved spec and save `docs/superpowers/plans/YYYY-MM-DD-i2-import-pages.md`.
4. Build it as [Working with agents](../agents.md) describes.
5. Branch: `i2-import-pages`. The pull request says `Closes #25`.
