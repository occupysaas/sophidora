# P5: Trash and archive

Issue: [#9](https://github.com/occupysaas/sophidora/issues/9)

- **Area:** Spaces and pages
- **Size:** Small
- **Needs:** [P3](p3-versions-drafts.md)
- **For 0.1.0:** no

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Delete to a trash, restore with children, and delete for good.
- Archive pages so they leave the tree and stay searchable on request.

## Out of scope

- Time limits for keeping content.

## Code areas

- `internal/trash`

## Decisions needed

- Where a restored page goes if its parent is gone.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Spec: run `superpowers:brainstorming` and settle the decisions above in `docs/superpowers/specs/YYYY-MM-DD-p5-trash-archive-design.md`.
3. Plan: run `superpowers:writing-plans` on the approved spec and save `docs/superpowers/plans/YYYY-MM-DD-p5-trash-archive.md`.
4. Build it as [Working with agents](../agents.md) describes.
5. Branch: `p5-trash-archive`. The pull request says `Closes #9`.
