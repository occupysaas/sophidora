# P3: Versions, drafts and conflicts

Issue: [#7](https://github.com/occupysaas/sophidora/issues/7)

- **Area:** Spaces and pages
- **Size:** Large
- **Needs:** [P2](p2-pages-tree.md)
- **For 0.1.0:** yes
- **Unblocks:** [P5](p5-trash-archive.md), [N1](n1-watching.md), [I2](i2-import-pages.md), [C2](c2-self-hosted-api.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Every published change is a version with author, time and note.
- Compare two versions and restore one.
- Private drafts that survive a closed browser.
- Say so when someone else published first, and lose neither text.

## Out of scope

- Editing together live.

## Code areas

- `internal/pages`
- `web/src/history`

## Decisions needed

- When drafts expire.
- How much of a large page's history is loaded at once.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Spec: run `superpowers:brainstorming` and settle the decisions above in `docs/superpowers/specs/YYYY-MM-DD-p3-versions-drafts-design.md`.
3. Plan: run `superpowers:writing-plans` on the approved spec and save `docs/superpowers/plans/YYYY-MM-DD-p3-versions-drafts.md`.
4. Build it as [Working with agents](../agents.md) describes.
5. Branch: `p3-versions-drafts`. The pull request says `Closes #7`.
