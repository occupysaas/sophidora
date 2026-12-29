# F3: Page format study

Issue: [#3](https://github.com/occupysaas/sophidora/issues/3)

- **Area:** Foundation
- **Size:** Medium
- **Needs:** [F1](f1-source-policy.md)
- **For 0.1.0:** yes
- **Unblocks:** [F4](f4-api-contract.md), [E1](e1-editor.md), [I1](i1-read-export.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Compare Gidora's document format (ADF, edited with ProseMirror) with alternatives for full pages.
- Convert made-up storage-format samples: tables, layouts, macros, task lists, pictures and links.
- Show that unknown content survives open, edit and save unchanged.
- Record the decision.

## Out of scope

- The editor itself (E1).
- Real customer exports (I7).

## Code areas

- `spikes/page-format`
- `docs/compat/decisions.md`

## Decisions needed

- The stored format.
- How a macro without an equivalent is stored and shown.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Spec: run `superpowers:brainstorming` and settle the decisions above in `docs/superpowers/specs/YYYY-MM-DD-f3-page-format-study-design.md`.
3. Plan: run `superpowers:writing-plans` on the approved spec and save `docs/superpowers/plans/YYYY-MM-DD-f3-page-format-study.md`.
4. Build it as [Working with agents](../agents.md) describes.
5. Branch: `f3-page-format-study`. The pull request says `Closes #3`.
