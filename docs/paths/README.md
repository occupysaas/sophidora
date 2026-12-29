# Sophidora roadmap

This page splits Sophidora into items that several people and their agents can build at once. Each has a one-page brief here and an issue labelled `path`. The design behind it is [the roadmap design](../superpowers/specs/2026-12-28-sophidora-roadmap-design.md).

**Only the "Needs" column decides the order.** An item can be claimed when everything it needs has merged. GitHub shows the same on each issue as "Blocked by".

What may come after 0.1.0 is in [a list of its own](../after-0.1.0.md), where votes help set the order.

## Free on day one

- [F1](f1-source-policy.md) Source policy and project rules (maintainer-only)

Merging F1 frees [F2](f2-skeleton-from-gidora.md) (Server and app skeleton from Gidora) and [F3](f3-page-format-study.md) (Page format study).

The live status is always the issue list:

```bash
gh issue list -R occupysaas/sophidora --label path --state open --limit 100
```

## Items

### Foundation

| Item | Size | Needs | 0.1.0 | Issue |
|---|---|---|---|---|
| [F1 Source policy and project rules](f1-source-policy.md) (maintainer-only) | Small | nothing | yes | [#1](https://github.com/occupysaas/sophidora/issues/1) |
| [F2 Server and app skeleton from Gidora](f2-skeleton-from-gidora.md) | Large | F1 | yes | [#2](https://github.com/occupysaas/sophidora/issues/2) |
| [F3 Page format study](f3-page-format-study.md) | Medium | F1 | yes | [#3](https://github.com/occupysaas/sophidora/issues/3) |
| [F4 API contract and mock server](f4-api-contract.md) | Large | F2, F3 | yes | [#4](https://github.com/occupysaas/sophidora/issues/4) |

### Spaces and pages

| Item | Size | Needs | 0.1.0 | Issue |
|---|---|---|---|---|
| [P1 Spaces](p1-spaces.md) | Medium | F4 | yes | [#5](https://github.com/occupysaas/sophidora/issues/5) |
| [P2 Pages and the page tree](p2-pages-tree.md) | Large | P1 | yes | [#6](https://github.com/occupysaas/sophidora/issues/6) |
| [P3 Versions, drafts and conflicts](p3-versions-drafts.md) | Large | P2 | yes | [#7](https://github.com/occupysaas/sophidora/issues/7) |
| [P4 Files and pictures on pages](p4-files.md) | Medium | P2 | yes | [#8](https://github.com/occupysaas/sophidora/issues/8) |
| [P5 Trash and archive](p5-trash-archive.md) | Small | P3 | later | [#9](https://github.com/occupysaas/sophidora/issues/9) |

### Permissions

| Item | Size | Needs | 0.1.0 | Issue |
|---|---|---|---|---|
| [A1 Space permissions](a1-space-permissions.md) | Large | P1 | yes | [#10](https://github.com/occupysaas/sophidora/issues/10) |
| [A2 Page restrictions](a2-page-restrictions.md) | Large | P2, A1 | yes | [#11](https://github.com/occupysaas/sophidora/issues/11) |

### Editor

| Item | Size | Needs | 0.1.0 | Issue |
|---|---|---|---|---|
| [E1 Page view and editor](e1-editor.md) | Large | P2, F3 | yes | [#12](https://github.com/occupysaas/sophidora/issues/12) |
| [E2 Tables](e2-tables.md) | Large | E1 | yes | [#13](https://github.com/occupysaas/sophidora/issues/13) |
| [E3 Panels, sections and other blocks](e3-page-blocks.md) | Medium | E1 | yes | [#14](https://github.com/occupysaas/sophidora/issues/14) |
| [E4 Comments on pages and on text](e4-comments.md) | Large | E1 | yes | [#15](https://github.com/occupysaas/sophidora/issues/15) |
| [E5 Links between pages, and mentions](e5-links-mentions.md) | Medium | E1 | yes | [#16](https://github.com/occupysaas/sophidora/issues/16) |
| [E6 Page templates](e6-templates.md) | Medium | E1 | later | [#17](https://github.com/occupysaas/sophidora/issues/17) |
| [E7 Labels](e7-labels.md) | Small | P2 | later | [#18](https://github.com/occupysaas/sophidora/issues/18) |

### Search and notifications

| Item | Size | Needs | 0.1.0 | Issue |
|---|---|---|---|---|
| [S1 Text search](s1-search.md) | Large | P2, A2 | yes | [#19](https://github.com/occupysaas/sophidora/issues/19) |
| [S2 Search query language](s2-query-language.md) | Large | S1 | later | [#20](https://github.com/occupysaas/sophidora/issues/20) |
| [N1 Watching, notifications and email](n1-watching.md) | Medium | P3, E4 | yes | [#21](https://github.com/occupysaas/sophidora/issues/21) |

### Gidora

| Item | Size | Needs | 0.1.0 | Issue |
|---|---|---|---|---|
| [G1 Gidora issues on pages](g1-gidora-issues.md) | Medium | E5 | yes | [#22](https://github.com/occupysaas/sophidora/issues/22) |
| [G2 Pages on Gidora issues](g2-pages-on-issues.md) | Medium | G1 | later | [#23](https://github.com/occupysaas/sophidora/issues/23) |

### Confluence import

| Item | Size | Needs | 0.1.0 | Issue |
|---|---|---|---|---|
| [I1 Read a space export and report](i1-read-export.md) | Large | F3 | yes | [#24](https://github.com/occupysaas/sophidora/issues/24) |
| [I2 Import spaces, pages and history](i2-import-pages.md) | Large | I1, P3 | yes | [#25](https://github.com/occupysaas/sophidora/issues/25) |
| [I3 Import files and comments](i3-import-files-comments.md) | Medium | I2, P4, E4 | yes | [#26](https://github.com/occupysaas/sophidora/issues/26) |
| [I4 Match people, and import permissions](i4-import-people-permissions.md) | Large | I2, A2 | yes | [#27](https://github.com/occupysaas/sophidora/issues/27) |
| [I5 Convert common macros](i5-import-macros.md) | Large | I2, E3 | yes | [#28](https://github.com/occupysaas/sophidora/issues/28) |
| [I6 Page to run an import](i6-import-page.md) | Medium | I2 | yes | [#29](https://github.com/occupysaas/sophidora/issues/29) |
| [I7 Try real exports, and a guide](i7-real-export-check.md) (maintainer-only) | Medium | I3, I4, I5, I6 | yes | [#30](https://github.com/occupysaas/sophidora/issues/30) |

### Confluence-compatible API

| Item | Size | Needs | 0.1.0 | Issue |
|---|---|---|---|---|
| [C1 The rest of the compatible API](c1-compatible-rest.md) | Large | P4, E4, E7, S2 | later | [#31](https://github.com/occupysaas/sophidora/issues/31) |
| [C2 Compatible API for self-hosted programs](c2-self-hosted-api.md) | Large | P3, A2 | later | [#32](https://github.com/occupysaas/sophidora/issues/32) |
| [C3 Checks with unmodified programs](c3-client-checks.md) | Medium | P2 | later | [#33](https://github.com/occupysaas/sophidora/issues/33) |

### Release

| Item | Size | Needs | 0.1.0 | Issue |
|---|---|---|---|---|
| [R1 Releases, upgrade and backup](r1-release-pipeline.md) | Medium | F2 | yes | [#34](https://github.com/occupysaas/sophidora/issues/34) |
| [R2 Security review](r2-security-review.md) (maintainer-only) | Medium | A2, E1, S1, I4, N1 | yes | [#35](https://github.com/occupysaas/sophidora/issues/35) |
| [R3 Release 0.1.0](r3-first-release.md) (maintainer-only) | Small | E2, E5, G1, I7, R1, R2 | yes | [#36](https://github.com/occupysaas/sophidora/issues/36) |

## Claiming

- **Claim:** comment `claiming` on the issue. The maintainer confirms by adding `claimed` and assigning you.
- **First comment wins** until the maintainer confirms or declines it.
- **Release:** comment `released` if you stop, and say where the work stands.
- **Finish:** the pull request says `Closes #<issue>`.

## Free items

An item is free when its issue is open, it has no `claimed` label and no waiting `claiming` comment, everything it needs has merged, and it isn't `maintainer-only` (unless you are the maintainer).

## Shared files

Two free items can still touch the same file. The ones to watch are the API contract, the database migrations, the language files and the route list.

- Change them in the smallest commit you can, and merge from `main` before opening the pull request.
- A migration takes its number when its branch merges: the next one after the latest on `main`. Never edit one that has merged.
