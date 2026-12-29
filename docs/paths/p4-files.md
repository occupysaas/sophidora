# P4: Files and pictures on pages

Issue: [#8](https://github.com/occupysaas/sophidora/issues/8)

- **Area:** Spaces and pages
- **Size:** Medium
- **Needs:** [P2](p2-pages-tree.md)
- **For 0.1.0:** yes
- **Unblocks:** [I3](i3-import-files-comments.md), [C1](c1-compatible-rest.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Attach, replace, list and delete files, with versions.
- Pictures in the text, with previews.
- Database or bucket storage, as in Gidora.

## Out of scope

- Editing files.

## Code areas

- `internal/attachments`
- `web/src/files`

## Decisions needed

- Whether a file belongs to a page or a space.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Spec: run `superpowers:brainstorming` and settle the decisions above in `docs/superpowers/specs/YYYY-MM-DD-p4-files-design.md`.
3. Plan: run `superpowers:writing-plans` on the approved spec and save `docs/superpowers/plans/YYYY-MM-DD-p4-files.md`.
4. Build it as [Working with agents](../agents.md) describes.
5. Branch: `p4-files`. The pull request says `Closes #8`.
