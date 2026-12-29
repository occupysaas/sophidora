# A2: Page restrictions

Issue: [#11](https://github.com/occupysaas/sophidora/issues/11)

- **Area:** Permissions
- **Size:** Large
- **Needs:** [P2](p2-pages-tree.md), [A1](a1-space-permissions.md)
- **For 0.1.0:** yes
- **Unblocks:** [S1](s1-search.md), [I4](i4-import-people-permissions.md), [C2](c2-self-hosted-api.md), [R2](r2-security-review.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Limit who can view or edit a page. View limits pass down to child pages.
- Lists, tree, search, files, history and notifications all respect them.
- Tests with someone who isn't allowed, for every read path.

## Out of scope

- Links that work without an account.

## Code areas

- `internal/access`
- `internal/pages`

## Decisions needed

- What a person sees when a parent is hidden and a child is not.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Spec: run `superpowers:brainstorming` and settle the decisions above in `docs/superpowers/specs/YYYY-MM-DD-a2-page-restrictions-design.md`.
3. Plan: run `superpowers:writing-plans` on the approved spec and save `docs/superpowers/plans/YYYY-MM-DD-a2-page-restrictions.md`.
4. Build it as [Working with agents](../agents.md) describes.
5. Branch: `a2-page-restrictions`. The pull request says `Closes #11`.
