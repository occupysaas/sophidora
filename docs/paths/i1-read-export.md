# I1: Read a space export and report

Issue: [#24](https://github.com/occupysaas/sophidora/issues/24)

- **Area:** Confluence import
- **Size:** Large
- **Needs:** [F3](f3-page-format-study.md)
- **For 0.1.0:** yes
- **Unblocks:** [I2](i2-import-pages.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Read a space export: descriptor, content, versions, comments, permissions and files.
- A command that reports what would arrive and what would not, without a database.
- Handle one-sided parent links, repeated version numbers, broken characters and extra spaces in the file.
- Made-up test files only.

## Out of scope

- Writing to the database (I2).
- Reading XWiki's code. Its format guide is a source, its code is not.

## Code areas

- `internal/confluence`
- `cmd/sophidora`

## Decisions needed

- Memory limits for very large exports.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Spec: run `superpowers:brainstorming` and settle the decisions above in `docs/superpowers/specs/YYYY-MM-DD-i1-read-export-design.md`.
3. Plan: run `superpowers:writing-plans` on the approved spec and save `docs/superpowers/plans/YYYY-MM-DD-i1-read-export.md`.
4. Build it as [Working with agents](../agents.md) describes.
5. Branch: `i1-read-export`. The pull request says `Closes #24`.
