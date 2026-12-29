# I5: Convert common macros

Issue: [#28](https://github.com/occupysaas/sophidora/issues/28)

- **Area:** Confluence import
- **Size:** Large
- **Needs:** [I2](i2-import-pages.md), [E3](e3-page-blocks.md)
- **For 0.1.0:** yes
- **Unblocks:** [I7](i7-real-export-check.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Convert the common built-in macros to Sophidora blocks.
- Show the rest as a labelled placeholder that keeps its original text.

## Out of scope

- Macros of paid add-ons.

## Code areas

- `internal/confluence/macros`

## Decisions needed

- The list of macros, ranked from I1 reports.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Spec: run `superpowers:brainstorming` and settle the decisions above in `docs/superpowers/specs/YYYY-MM-DD-i5-import-macros-design.md`.
3. Plan: run `superpowers:writing-plans` on the approved spec and save `docs/superpowers/plans/YYYY-MM-DD-i5-import-macros.md`.
4. Build it as [Working with agents](../agents.md) describes.
5. Branch: `i5-import-macros`. The pull request says `Closes #28`.
