# G1: Gidora issues on pages

Issue: [#22](https://github.com/occupysaas/sophidora/issues/22)

- **Area:** Gidora
- **Size:** Medium
- **Needs:** [E5](e5-links-mentions.md)
- **For 0.1.0:** yes
- **Unblocks:** [G2](g2-pages-on-issues.md), [R3](r3-first-release.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Show a pasted Gidora issue link with its title and status, as the reader may see it.
- A block that lists issues for a search.

## Out of scope

- Creating issues from a page.

## Code areas

- `internal/gidora`
- `web/src/richtext`

## Decisions needed

- How the two servers trust each other on behalf of a person.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Spec: run `superpowers:brainstorming` and settle the decisions above in `docs/superpowers/specs/YYYY-MM-DD-g1-gidora-issues-design.md`.
3. Plan: run `superpowers:writing-plans` on the approved spec and save `docs/superpowers/plans/YYYY-MM-DD-g1-gidora-issues.md`.
4. Build it as [Working with agents](../agents.md) describes.
5. Branch: `g1-gidora-issues`. The pull request says `Closes #22`.
