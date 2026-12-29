# N1: Watching, notifications and email

Issue: [#21](https://github.com/occupysaas/sophidora/issues/21)

- **Area:** Search and notifications
- **Size:** Medium
- **Needs:** [P3](p3-versions-drafts.md), [E4](e4-comments.md)
- **For 0.1.0:** yes
- **Unblocks:** [R2](r2-security-review.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Watch a page or space. Tell people about edits, comments and mentions in the app and by email.
- Never tell anyone about something they can't see.

## Out of scope

- Daily summaries.

## Code areas

- `internal/notifications`

## Decisions needed

- What people watch by default.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Spec: run `superpowers:brainstorming` and settle the decisions above in `docs/superpowers/specs/YYYY-MM-DD-n1-watching-design.md`.
3. Plan: run `superpowers:writing-plans` on the approved spec and save `docs/superpowers/plans/YYYY-MM-DD-n1-watching.md`.
4. Build it as [Working with agents](../agents.md) describes.
5. Branch: `n1-watching`. The pull request says `Closes #21`.
