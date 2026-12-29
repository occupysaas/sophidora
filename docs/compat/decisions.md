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
| 7 | 2026-12-28 | F4 | The contract is written by hand and lists planned operations with `x-planned`. | Atlassian's description names no licence. The interface can start before the server. [Design](../superpowers/specs/2026-12-28-f4-api-contract-design.md) |
| 8 | 2026-12-28 | F4 | Bodies are read and written as `storage` only. Other formats, and parameters of the public reference that we don't support, get 400. | Ignoring them would lose text or return the wrong pages without a word. |
| 9 | 2026-12-28 | F4 | An outdated version number gets 409. Something that a person can see but not do gets 403, and what they can't see 404. | The reference doesn't say. Programs can tell a conflict from a mistake, and nobody learns that a hidden page exists. |
| 10 | 2026-12-28 | F4 | Errors under `/wiki` look like our own. `parentId` is null at the top of a space. Lists of values can be separated by commas or repeated. | The reference doesn't say. |
| 11 | 2026-12-28 | F4 | Lists of our own have at most 100 items, those of Confluence's API 250. | The UI guidelines ask for the first, programs for the second. |
