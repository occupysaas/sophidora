# I6: Page to run an import

Issue: [#29](https://github.com/occupysaas/sophidora/issues/29)

- **Area:** Confluence import
- **Size:** Medium
- **Needs:** [I2](i2-import-pages.md)
- **For 0.1.0:** yes
- **Unblocks:** [I7](i7-real-export-check.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Upload an export or choose one on the server, watch progress, and read the report.

## Out of scope

- Importing from Confluence Cloud.

## Code areas

- `web/src/import`
- `internal/confluence`

## Decisions needed

- The size limit for uploads.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Spec: run `superpowers:brainstorming` and settle the decisions above in `docs/superpowers/specs/YYYY-MM-DD-i6-import-page-design.md`.
3. Plan: run `superpowers:writing-plans` on the approved spec and save `docs/superpowers/plans/YYYY-MM-DD-i6-import-page.md`.
4. Build it as [Working with agents](../agents.md) describes.
5. Branch: `i6-import-page`. The pull request says `Closes #29`.
