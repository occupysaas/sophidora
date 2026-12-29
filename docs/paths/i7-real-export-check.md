# I7: Try real exports, and a guide

Issue: [#30](https://github.com/occupysaas/sophidora/issues/30)

- **Area:** Confluence import
- **Size:** Medium
- **Needs:** [I3](i3-import-files-comments.md), [I4](i4-import-people-permissions.md), [I5](i5-import-macros.md), [I6](i6-import-page.md)
- **For 0.1.0:** yes
- **Notes:** maintainer-only
- **Unblocks:** [R3](r3-first-release.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Import real spaces, with their owner's permission.
- A guide for moving from Confluence.

## Out of scope

- Putting any real data in the repository.

## Code areas

- `docs/import-from-confluence.md`

## Decisions needed

- Which versions of Confluence are supported.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Spec: run `superpowers:brainstorming` and settle the decisions above in `docs/superpowers/specs/YYYY-MM-DD-i7-real-export-check-design.md`.
3. Plan: run `superpowers:writing-plans` on the approved spec and save `docs/superpowers/plans/YYYY-MM-DD-i7-real-export-check.md`.
4. Build it as [Working with agents](../agents.md) describes.
5. Branch: `i7-real-export-check`. The pull request says `Closes #30`.
