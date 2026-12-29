# R2: Security review

Issue: [#35](https://github.com/occupysaas/sophidora/issues/35)

- **Area:** Release
- **Size:** Medium
- **Needs:** [A2](a2-page-restrictions.md), [E1](e1-editor.md), [S1](s1-search.md), [I4](i4-import-people-permissions.md), [N1](n1-watching.md)
- **For 0.1.0:** yes
- **Notes:** maintainer-only
- **Unblocks:** [R3](r3-first-release.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Review access on every read path, outside content, uploads and imports.

## Out of scope

- Paid audits.

## Code areas

- `docs/reviews`

## Decisions needed

- What must be fixed before 0.1.0.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Spec: run `superpowers:brainstorming` and settle the decisions above in `docs/superpowers/specs/YYYY-MM-DD-r2-security-review-design.md`.
3. Plan: run `superpowers:writing-plans` on the approved spec and save `docs/superpowers/plans/YYYY-MM-DD-r2-security-review.md`.
4. Build it as [Working with agents](../agents.md) describes.
5. Branch: `r2-security-review`. The pull request says `Closes #35`.
