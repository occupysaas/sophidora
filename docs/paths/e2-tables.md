# E2: Tables

Issue: [#13](https://github.com/occupysaas/sophidora/issues/13)

- **Area:** Editor
- **Size:** Large
- **Needs:** [E1](e1-editor.md)
- **For 0.1.0:** yes
- **Unblocks:** [R3](r3-first-release.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Add, remove and move rows and columns, merge cells, header rows, and column widths.
- Tables that are wider than the page scroll on their own.

## Out of scope

- Formulas and sorting.

## Code areas

- `web/src/richtext/tables`

## Decisions needed

- Whether to add a table package or write one, under the licence rules.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Spec: run `superpowers:brainstorming` and settle the decisions above in `docs/superpowers/specs/YYYY-MM-DD-e2-tables-design.md`.
3. Plan: run `superpowers:writing-plans` on the approved spec and save `docs/superpowers/plans/YYYY-MM-DD-e2-tables.md`.
4. Build it as [Working with agents](../agents.md) describes.
5. Branch: `e2-tables`. The pull request says `Closes #13`.
