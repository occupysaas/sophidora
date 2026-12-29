# S2: Search query language

Issue: [#20](https://github.com/occupysaas/sophidora/issues/20)

- **Area:** Search and notifications
- **Size:** Large
- **Needs:** [S1](s1-search.md)
- **For 0.1.0:** no
- **Unblocks:** [C1](c1-compatible-rest.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- A small query language for programs and saved searches, using Gidora's JQL parser as the starting point.

## Out of scope

- Suggestions while typing.

## Code areas

- `internal/query`

## Decisions needed

- Which fields and operators C1 needs.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Spec: run `superpowers:brainstorming` and settle the decisions above in `docs/superpowers/specs/YYYY-MM-DD-s2-query-language-design.md`.
3. Plan: run `superpowers:writing-plans` on the approved spec and save `docs/superpowers/plans/YYYY-MM-DD-s2-query-language.md`.
4. Build it as [Working with agents](../agents.md) describes.
5. Branch: `s2-query-language`. The pull request says `Closes #20`.
