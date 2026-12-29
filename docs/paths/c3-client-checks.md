# C3: Checks with unmodified programs

Issue: [#33](https://github.com/occupysaas/sophidora/issues/33)

- **Area:** Confluence-compatible API
- **Size:** Medium
- **Needs:** [P2](p2-pages-tree.md)
- **For 0.1.0:** no

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Run open-source Confluence clients, unmodified, against Sophidora in CI.

## Out of scope

- Paid add-ons.

## Code areas

- `compat/clients`

## Decisions needed

- Which clients, after checking their licences.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Spec: run `superpowers:brainstorming` and settle the decisions above in `docs/superpowers/specs/YYYY-MM-DD-c3-client-checks-design.md`.
3. Plan: run `superpowers:writing-plans` on the approved spec and save `docs/superpowers/plans/YYYY-MM-DD-c3-client-checks.md`.
4. Build it as [Working with agents](../agents.md) describes.
5. Branch: `c3-client-checks`. The pull request says `Closes #33`.
