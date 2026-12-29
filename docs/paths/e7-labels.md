# E7: Labels

Issue: [#18](https://github.com/occupysaas/sophidora/issues/18)

- **Area:** Editor
- **Size:** Small
- **Needs:** [P2](p2-pages-tree.md)
- **For 0.1.0:** no
- **Unblocks:** [C1](c1-compatible-rest.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Add and remove labels, and list pages by label.

## Out of scope

- Personal labels.

## Code areas

- `internal/labels`

## Decisions needed

- Allowed characters, so that imported labels fit.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Spec: run `superpowers:brainstorming` and settle the decisions above in `docs/superpowers/specs/YYYY-MM-DD-e7-labels-design.md`.
3. Plan: run `superpowers:writing-plans` on the approved spec and save `docs/superpowers/plans/YYYY-MM-DD-e7-labels.md`.
4. Build it as [Working with agents](../agents.md) describes.
5. Branch: `e7-labels`. The pull request says `Closes #18`.
