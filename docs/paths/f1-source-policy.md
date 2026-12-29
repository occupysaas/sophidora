# F1: Source policy and project rules

Issue: [#1](https://github.com/occupysaas/sophidora/issues/1)

- **Area:** Foundation
- **Size:** Small
- **Needs:** nothing
- **For 0.1.0:** yes
- **Notes:** maintainer-only
- **Unblocks:** [F2](f2-skeleton-from-gidora.md), [F3](f3-page-format-study.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- CLEAN_ROOM.md with permitted sources, observation rules and the maintainer's risk decision for Confluence, worded as in Gidora.
- AGENTS.md, CONTRIBUTING.md, NOTICE, SECURITY.md and the pull request template, adapted from Gidora.
- The labels `path`, `claimed` and `maintainer-only`.

## Out of scope

- Any code.

## Code areas

- repository root
- `.github/`

## Decisions needed

- Which Confluence sources are permitted: Cloud v2 docs, self-hosted docs and XWiki's format guide.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Spec: run `superpowers:brainstorming` and settle the decisions above in `docs/superpowers/specs/YYYY-MM-DD-f1-source-policy-design.md`.
3. Plan: run `superpowers:writing-plans` on the approved spec and save `docs/superpowers/plans/YYYY-MM-DD-f1-source-policy.md`.
4. Build it as [Working with agents](../agents.md) describes.
5. Branch: `f1-source-policy`. The pull request says `Closes #1`.
