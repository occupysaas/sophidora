# E1: Page view and editor

Issue: [#12](https://github.com/occupysaas/sophidora/issues/12)

- **Area:** Editor
- **Size:** Large
- **Needs:** [P2](p2-pages-tree.md), [F3](f3-page-format-study.md)
- **For 0.1.0:** yes
- **Unblocks:** [E2](e2-tables.md), [E3](e3-page-blocks.md), [E4](e4-comments.md), [E5](e5-links-mentions.md), [E6](e6-templates.md), [R2](r2-security-review.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Show and edit a page with headings, lists, links, code, quotes, tasks and pictures.
- Paste from web pages and office programs without losing text.
- Keyboard and screen-reader use, and right-to-left text.

## Out of scope

- Tables (E2).
- Panels and layouts (E3).

## Code areas

- `web/src/richtext`
- `web/src/pages`

## Decisions needed

- What changes from Gidora's editor, and what stays the same in both.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Spec: run `superpowers:brainstorming` and settle the decisions above in `docs/superpowers/specs/YYYY-MM-DD-e1-editor-design.md`.
3. Plan: run `superpowers:writing-plans` on the approved spec and save `docs/superpowers/plans/YYYY-MM-DD-e1-editor.md`.
4. Build it as [Working with agents](../agents.md) describes.
5. Branch: `e1-editor`. The pull request says `Closes #12`.
