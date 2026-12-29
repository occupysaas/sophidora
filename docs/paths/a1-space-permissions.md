# A1: Space permissions

Issue: [#10](https://github.com/occupysaas/sophidora/issues/10)

- **Area:** Permissions
- **Size:** Large
- **Needs:** [P1](p1-spaces.md)
- **For 0.1.0:** yes
- **Unblocks:** [A2](a2-page-restrictions.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- View, add, edit, delete, comment and administer, for people, groups and everyone.
- One query-level rule that every read uses, like Gidora's `visible_projects`.
- A page to manage them.

## Out of scope

- Restrictions on single pages (A2).

## Code areas

- `internal/access`
- `web/src/permissions`

## Decisions needed

- Whether anonymous reading is in 0.1.0.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Spec: run `superpowers:brainstorming` and settle the decisions above in `docs/superpowers/specs/YYYY-MM-DD-a1-space-permissions-design.md`.
3. Plan: run `superpowers:writing-plans` on the approved spec and save `docs/superpowers/plans/YYYY-MM-DD-a1-space-permissions.md`.
4. Build it as [Working with agents](../agents.md) describes.
5. Branch: `a1-space-permissions`. The pull request says `Closes #10`.
