# C2: Compatible API for self-hosted programs

Issue: [#32](https://github.com/occupysaas/sophidora/issues/32)

- **Area:** Confluence-compatible API
- **Size:** Large
- **Needs:** [P3](p3-versions-drafts.md), [A2](a2-page-restrictions.md)
- **For 0.1.0:** no

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- The self-hosted Confluence paths that scripts of Data Center customers call.

## Out of scope

- Administration.

## Code areas

- `internal/compat/server`

## Decisions needed

- The list, from customers' own scripts.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Spec: run `superpowers:brainstorming` and settle the decisions above in `docs/superpowers/specs/YYYY-MM-DD-c2-self-hosted-api-design.md`.
3. Plan: run `superpowers:writing-plans` on the approved spec and save `docs/superpowers/plans/YYYY-MM-DD-c2-self-hosted-api.md`.
4. Build it as [Working with agents](../agents.md) describes.
5. Branch: `c2-self-hosted-api`. The pull request says `Closes #32`.
