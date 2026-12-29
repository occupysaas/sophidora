# E4: Comments on pages and on text

Issue: [#15](https://github.com/occupysaas/sophidora/issues/15)

- **Area:** Editor
- **Size:** Large
- **Needs:** [E1](e1-editor.md)
- **For 0.1.0:** yes
- **Unblocks:** [N1](n1-watching.md), [I3](i3-import-files-comments.md), [C1](c1-compatible-rest.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Comments under a page, and on selected text, with replies and resolve.
- Keep a text comment in place while the text around it changes.

## Out of scope

- Reactions.

## Code areas

- `internal/comments`
- `web/src/comments`

## Decisions needed

- What happens to a comment when its text is deleted.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Spec: run `superpowers:brainstorming` and settle the decisions above in `docs/superpowers/specs/YYYY-MM-DD-e4-comments-design.md`.
3. Plan: run `superpowers:writing-plans` on the approved spec and save `docs/superpowers/plans/YYYY-MM-DD-e4-comments.md`.
4. Build it as [Working with agents](../agents.md) describes.
5. Branch: `e4-comments`. The pull request says `Closes #15`.
