# E3: Panels, sections and other blocks

Issue: [#14](https://github.com/occupysaas/sophidora/issues/14)

- **Area:** Editor
- **Size:** Medium
- **Needs:** [E1](e1-editor.md)
- **For 0.1.0:** yes
- **Unblocks:** [I5](i5-import-macros.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Panels, expandable sections, status labels, columns, table of contents and a list of child pages.

## Out of scope

- Blocks from other programs.

## Code areas

- `web/src/richtext/blocks`

## Decisions needed

- Which blocks the importer needs most.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Spec: run `superpowers:brainstorming` and settle the decisions above in `docs/superpowers/specs/YYYY-MM-DD-e3-page-blocks-design.md`.
3. Plan: run `superpowers:writing-plans` on the approved spec and save `docs/superpowers/plans/YYYY-MM-DD-e3-page-blocks.md`.
4. Build it as [Working with agents](../agents.md) describes.
5. Branch: `e3-page-blocks`. The pull request says `Closes #14`.
