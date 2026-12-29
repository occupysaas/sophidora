# P2: Pages and the page tree

Issue: [#6](https://github.com/occupysaas/sophidora/issues/6)

- **Area:** Spaces and pages
- **Size:** Large
- **Needs:** [P1](p1-spaces.md)
- **For 0.1.0:** yes
- **Unblocks:** [P3](p3-versions-drafts.md), [P4](p4-files.md), [A2](a2-page-restrictions.md), [E1](e1-editor.md), [E7](e7-labels.md), [S1](s1-search.md), [C3](c3-client-checks.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Serve the contract's page operations. Create, read, edit, move, copy and order pages under a parent.
- The tree in the sidebar, loading only what is open.
- Refuse a move that would put a page under itself.

## Out of scope

- History (P3).
- The full editor (E1).

## Code areas

- `internal/pages`
- `web/src/pages`

## Decisions needed

- How order is stored so that a move changes few rows.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Spec: run `superpowers:brainstorming` and settle the decisions above in `docs/superpowers/specs/YYYY-MM-DD-p2-pages-tree-design.md`.
3. Plan: run `superpowers:writing-plans` on the approved spec and save `docs/superpowers/plans/YYYY-MM-DD-p2-pages-tree.md`.
4. Build it as [Working with agents](../agents.md) describes.
5. Branch: `p2-pages-tree`. The pull request says `Closes #6`.
