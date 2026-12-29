# Decisions

What we chose where the sources leave it open, or where the choice shapes the product. Newest last.

| # | Date | Item | Decision | Why |
|---|---|---|---|---|
| 1 | 2026-12-28 | F2 | The skeleton is copied from Servidora, which had already trimmed Gidora's. | It is Gidora's code, reviewed and tested, without the issue tracker. [Design](../superpowers/specs/2026-12-28-f2-skeleton-from-gidora-design.md) |
| 2 | 2026-12-28 | F2 | No shared library. A fix in shared code is checked against the sibling projects by hand. | Three young projects change too fast to agree on one. NOTICE records the commits. |
| 3 | 2026-12-28 | F2 | Our own API is under `/api/sophidora/1`. Unknown paths under `/wiki/api` and `/wiki/rest` answer 404 in JSON, never with the web app. | Confluence Cloud's public reference puts its API under `/wiki`. A program must not take a page for an answer. |
