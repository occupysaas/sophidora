# F4: API contract and mock server

Issue: [#4](https://github.com/occupysaas/sophidora/issues/4)

- **Area:** Foundation
- **Size:** Large
- **Needs:** [F2](f2-skeleton-from-gidora.md), [F3](f3-page-format-study.md)
- **For 0.1.0:** yes
- **Unblocks:** [P1](p1-spaces.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- The part of the Confluence Cloud v2 API that 0.1.0 needs, described in our own OpenAPI file, with the source of each operation.
- Sophidora's own operations under `/api/sophidora/1/` for what that API doesn't cover.
- Generated Go and TypeScript types, and a mock server, so interface work can start early.

## Out of scope

- Working endpoints.
- Copying or generating from Atlassian's description file. Unlike Jira's, it names no licence, so it can't go into an Apache-2.0 repository.

## Code areas

- `api/`
- `web/src/api`
- `web/mock`
- `internal/api`

## Decisions needed

- Which operations are in 0.1.0.
- Which body formats each operation accepts.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Spec: run `superpowers:brainstorming` and settle the decisions above in `docs/superpowers/specs/YYYY-MM-DD-f4-api-contract-design.md`.
3. Plan: run `superpowers:writing-plans` on the approved spec and save `docs/superpowers/plans/YYYY-MM-DD-f4-api-contract.md`.
4. Build it as [Working with agents](../agents.md) describes.
5. Branch: `f4-api-contract`. The pull request says `Closes #4`.
