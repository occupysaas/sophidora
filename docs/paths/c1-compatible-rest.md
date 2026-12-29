# C1: The rest of the compatible API

Issue: [#31](https://github.com/occupysaas/sophidora/issues/31)

- **Area:** Confluence-compatible API
- **Size:** Large
- **Needs:** [P4](p4-files.md), [E4](e4-comments.md), [E7](e7-labels.md), [S2](s2-query-language.md)
- **For 0.1.0:** no

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- The v2 operations that 0.1.0 leaves out, and search.

## Out of scope

- Whiteboards and databases.

## Code areas

- `internal/compat`

## Decisions needed

- Which operations real programs use.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Spec: run `superpowers:brainstorming` and settle the decisions above in `docs/superpowers/specs/YYYY-MM-DD-c1-compatible-rest-design.md`.
3. Plan: run `superpowers:writing-plans` on the approved spec and save `docs/superpowers/plans/YYYY-MM-DD-c1-compatible-rest.md`.
4. Build it as [Working with agents](../agents.md) describes.
5. Branch: `c1-compatible-rest`. The pull request says `Closes #31`.
