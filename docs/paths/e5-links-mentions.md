# E5: Links between pages, and mentions

Issue: [#16](https://github.com/occupysaas/sophidora/issues/16)

- **Area:** Editor
- **Size:** Medium
- **Needs:** [E1](e1-editor.md)
- **For 0.1.0:** yes
- **Unblocks:** [G1](g1-gidora-issues.md), [R3](r3-first-release.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Search for a page while typing a link. Links survive renames and moves.
- Show which pages link here.
- Mention people.

## Out of scope

- Link previews for outside sites.

## Code areas

- `internal/links`
- `web/src/richtext`

## Decisions needed

- How a link to a page someone can't see is shown.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Spec: run `superpowers:brainstorming` and settle the decisions above in `docs/superpowers/specs/YYYY-MM-DD-e5-links-mentions-design.md`.
3. Plan: run `superpowers:writing-plans` on the approved spec and save `docs/superpowers/plans/YYYY-MM-DD-e5-links-mentions.md`.
4. Build it as [Working with agents](../agents.md) describes.
5. Branch: `e5-links-mentions`. The pull request says `Closes #16`.
