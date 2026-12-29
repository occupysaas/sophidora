# Sophidora roadmap

This page splits Sophidora into items that several people and their agents can build at once. Each has a one-page brief here and an issue labelled `path`. The design behind it is [the roadmap design](../superpowers/specs/2026-12-28-sophidora-roadmap-design.md).

**Only the "Needs" column decides the order.** An item can be claimed when everything it needs has merged. GitHub shows the same on each issue as "Blocked by".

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
| [F1 Source policy and project rules](f1-source-policy.md) (maintainer-only) | Small | nothing | yes | {{issue:F1}} |
| [F2 Server and app skeleton from Gidora](f2-skeleton-from-gidora.md) | Large | F1 | yes | {{issue:F2}} |
| [F3 Page format study](f3-page-format-study.md) | Medium | F1 | yes | {{issue:F3}} |
| [F4 API contract and mock server](f4-api-contract.md) | Large | F2, F3 | yes | {{issue:F4}} |

### Spaces and pages

| Item | Size | Needs | 0.1.0 | Issue |
|---|---|---|---|---|
| [P1 Spaces](p1-spaces.md) | Medium | F4 | yes | {{issue:P1}} |
| [P2 Pages and the page tree](p2-pages-tree.md) | Large | P1 | yes | {{issue:P2}} |
| [P3 Versions, drafts and conflicts](p3-versions-drafts.md) | Large | P2 | yes | {{issue:P3}} |
| [P4 Files and pictures on pages](p4-files.md) | Medium | P2 | yes | {{issue:P4}} |
| [P5 Trash and archive](p5-trash-archive.md) | Small | P3 | later | {{issue:P5}} |

### Permissions

| Item | Size | Needs | 0.1.0 | Issue |
|---|---|---|---|---|
| [A1 Space permissions](a1-space-permissions.md) | Large | P1 | yes | {{issue:A1}} |
| [A2 Page restrictions](a2-page-restrictions.md) | Large | P2, A1 | yes | {{issue:A2}} |

### Editor

| Item | Size | Needs | 0.1.0 | Issue |
|---|---|---|---|---|
| [E1 Page view and editor](e1-editor.md) | Large | P2, F3 | yes | {{issue:E1}} |
| [E2 Tables](e2-tables.md) | Large | E1 | yes | {{issue:E2}} |
| [E3 Panels, sections and other blocks](e3-page-blocks.md) | Medium | E1 | yes | {{issue:E3}} |
| [E4 Comments on pages and on text](e4-comments.md) | Large | E1 | yes | {{issue:E4}} |
| [E5 Links between pages, and mentions](e5-links-mentions.md) | Medium | E1 | yes | {{issue:E5}} |
| [E6 Page templates](e6-templates.md) | Medium | E1 | later | {{issue:E6}} |
| [E7 Labels](e7-labels.md) | Small | P2 | later | {{issue:E7}} |

### Search and notifications

| Item | Size | Needs | 0.1.0 | Issue |
|---|---|---|---|---|
| [S1 Text search](s1-search.md) | Large | P2, A2 | yes | {{issue:S1}} |
| [S2 Search query language](s2-query-language.md) | Large | S1 | later | {{issue:S2}} |
| [N1 Watching, notifications and email](n1-watching.md) | Medium | P3, E4 | yes | {{issue:N1}} |

### Gidora

| Item | Size | Needs | 0.1.0 | Issue |
|---|---|---|---|---|
| [G1 Gidora issues on pages](g1-gidora-issues.md) | Medium | E5 | yes | {{issue:G1}} |
| [G2 Pages on Gidora issues](g2-pages-on-issues.md) | Medium | G1 | later | {{issue:G2}} |

### Confluence import

| Item | Size | Needs | 0.1.0 | Issue |
|---|---|---|---|---|
| [I1 Read a space export and report](i1-read-export.md) | Large | F3 | yes | {{issue:I1}} |
| [I2 Import spaces, pages and history](i2-import-pages.md) | Large | I1, P3 | yes | {{issue:I2}} |
| [I3 Import files and comments](i3-import-files-comments.md) | Medium | I2, P4, E4 | yes | {{issue:I3}} |
| [I4 Match people, and import permissions](i4-import-people-permissions.md) | Large | I2, A2 | yes | {{issue:I4}} |
| [I5 Convert common macros](i5-import-macros.md) | Large | I2, E3 | yes | {{issue:I5}} |
| [I6 Page to run an import](i6-import-page.md) | Medium | I2 | yes | {{issue:I6}} |
| [I7 Try real exports, and a guide](i7-real-export-check.md) (maintainer-only) | Medium | I3, I4, I5, I6 | yes | {{issue:I7}} |

### Confluence-compatible API

| Item | Size | Needs | 0.1.0 | Issue |
|---|---|---|---|---|
| [C1 The rest of the compatible API](c1-compatible-rest.md) | Large | P4, E4, E7, S2 | later | {{issue:C1}} |
| [C2 Compatible API for self-hosted programs](c2-self-hosted-api.md) | Large | P3, A2 | later | {{issue:C2}} |
| [C3 Checks with unmodified programs](c3-client-checks.md) | Medium | P2 | later | {{issue:C3}} |

### Release

| Item | Size | Needs | 0.1.0 | Issue |
|---|---|---|---|---|
| [R1 Releases, upgrade and backup](r1-release-pipeline.md) | Medium | F2 | yes | {{issue:R1}} |
| [R2 Security review](r2-security-review.md) (maintainer-only) | Medium | A2, E1, S1, I4, N1 | yes | {{issue:R2}} |
| [R3 Release 0.1.0](r3-first-release.md) (maintainer-only) | Small | E2, E5, G1, I7, R1, R2 | yes | {{issue:R3}} |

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
