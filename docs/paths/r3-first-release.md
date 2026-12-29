# R3: Release 0.1.0

Issue: [#36](https://github.com/occupysaas/sophidora/issues/36)

- **Area:** Release
- **Size:** Small
- **Needs:** [E2](e2-tables.md), [E5](e5-links-mentions.md), [G1](g1-gidora-issues.md), [I7](i7-real-export-check.md), [R1](r1-release-pipeline.md), [R2](r2-security-review.md)
- **For 0.1.0:** yes
- **Notes:** maintainer-only

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Release notes, quickstart, known gaps and the website entry.

## Out of scope

- The rest of the compatible API (C1 and C2).

## Code areas

- `docs/`
- CHANGELOG.md

## Decisions needed

- Whether the team's own docs have moved first.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Spec: run `superpowers:brainstorming` and settle the decisions above in `docs/superpowers/specs/YYYY-MM-DD-r3-first-release-design.md`.
3. Plan: run `superpowers:writing-plans` on the approved spec and save `docs/superpowers/plans/YYYY-MM-DD-r3-first-release.md`.
4. Build it as [Working with agents](../agents.md) describes.
5. Branch: `r3-first-release`. The pull request says `Closes #36`.
