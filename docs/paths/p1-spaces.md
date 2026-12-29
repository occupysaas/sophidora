# P1: Spaces

Issue: [#5](https://github.com/occupysaas/sophidora/issues/5)

- **Area:** Spaces and pages
- **Size:** Medium
- **Needs:** [F4](f4-api-contract.md)
- **For 0.1.0:** yes
- **Unblocks:** [P2](p2-pages-tree.md), [A1](a1-space-permissions.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Serve the contract's space operations. Create, edit, list and archive spaces with a key, name, home page and owner.
- Space list and space home in the app.

## Out of scope

- Permissions beyond owner and member (A1).

## Code areas

- `internal/spaces`
- `web/src/spaces`

## Decisions needed

- Rules for space keys, so that imported keys fit.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Spec: run `superpowers:brainstorming` and settle the decisions above in `docs/superpowers/specs/YYYY-MM-DD-p1-spaces-design.md`.
3. Plan: run `superpowers:writing-plans` on the approved spec and save `docs/superpowers/plans/YYYY-MM-DD-p1-spaces.md`.
4. Build it as [Working with agents](../agents.md) describes.
5. Branch: `p1-spaces`. The pull request says `Closes #5`.
