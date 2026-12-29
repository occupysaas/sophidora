# Decisions

What we chose where the sources leave it open, or where the choice shapes the product. Newest last.

| # | Date | Item | Decision | Why |
|---|---|---|---|---|
| 1 | 2026-12-28 | F2 | The skeleton is copied from Servidora, which had already trimmed Gidora's. | It is Gidora's code, reviewed and tested, without the issue tracker. [Design](../superpowers/specs/2026-12-28-f2-skeleton-from-gidora-design.md) |
| 2 | 2026-12-28 | F2 | No shared library. A fix in shared code is checked against the sibling projects by hand. | Three young projects change too fast to agree on one. NOTICE records the commits. |
| 3 | 2026-12-28 | F2 | Our own API is under `/api/sophidora/1`. Unknown paths under `/wiki/api` and `/wiki/rest` answer 404 in JSON, never with the web app. | Confluence Cloud's public reference puts its API under `/wiki`. A program must not take a page for an answer. |
| 4 | 2026-12-28 | F3 | Pages are stored as Gidora's document (JSON). Storage format is made from it. | The editor works with it today, and samples come back unchanged. [Study](../superpowers/specs/2026-12-28-f3-page-format-study-design.md) |
| 5 | 2026-12-28 | F3 | Every macro is stored in the same way, known or not. Only how it is shown depends on its name. | Supporting one more macro needs no migration, and the words in an unknown one can still be read and searched. |
| 6 | 2026-12-28 | F3 | Each conversion is written back and compared. What comes back different is kept as it was written. | A gap in the converter then shows as a placeholder, never as a loss. |
