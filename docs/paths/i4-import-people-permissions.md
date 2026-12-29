# I4: Match people, and import permissions

Issue: [#27](https://github.com/occupysaas/sophidora/issues/27)

- **Area:** Confluence import
- **Size:** Large
- **Needs:** [I2](i2-import-pages.md), [A2](a2-page-restrictions.md)
- **For 0.1.0:** yes
- **Unblocks:** [I7](i7-real-export-check.md), [R2](r2-security-review.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- A step to match people in the export with accounts, because space exports carry no account records.
- Space permissions and page restrictions.
- Import a restricted page as restricted, even when a person has no match.

## Out of scope

- Creating accounts.

## Code areas

- `internal/confluence`
- `web/src/import`

## Decisions needed

- The placeholder for someone who left.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Spec: run `superpowers:brainstorming` and settle the decisions above in `docs/superpowers/specs/YYYY-MM-DD-i4-import-people-permissions-design.md`.
3. Plan: run `superpowers:writing-plans` on the approved spec and save `docs/superpowers/plans/YYYY-MM-DD-i4-import-people-permissions.md`.
4. Build it as [Working with agents](../agents.md) describes.
5. Branch: `i4-import-people-permissions`. The pull request says `Closes #27`.
