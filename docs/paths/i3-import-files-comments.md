# I3: Import files and comments

Issue: [#26](https://github.com/occupysaas/sophidora/issues/26)

- **Area:** Confluence import
- **Size:** Medium
- **Needs:** [I2](i2-import-pages.md), [P4](p4-files.md), [E4](e4-comments.md)
- **For 0.1.0:** yes
- **Unblocks:** [I7](i7-real-export-check.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Files with their versions, page comments and text comments.

## Out of scope

- Reactions.

## Code areas

- `internal/confluence`

## Decisions needed

- What to do when a file is named but missing.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Spec: run `superpowers:brainstorming` and settle the decisions above in `docs/superpowers/specs/YYYY-MM-DD-i3-import-files-comments-design.md`.
3. Plan: run `superpowers:writing-plans` on the approved spec and save `docs/superpowers/plans/YYYY-MM-DD-i3-import-files-comments.md`.
4. Build it as [Working with agents](../agents.md) describes.
5. Branch: `i3-import-files-comments`. The pull request says `Closes #26`.
