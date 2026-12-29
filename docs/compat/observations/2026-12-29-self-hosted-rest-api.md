# Self-hosted Confluence REST API, from the public reference

Read on 2026-12-29 from the public Confluence Data Center REST API documentation
(`https://developer.atlassian.com/server/confluence/rest/v9217/` and
`https://developer.atlassian.com/server/confluence/confluence-rest-api-examples/`), in our own words.
No OpenAPI/Swagger description file was copied, and nothing was observed in a running Confluence.
`x-source` in `api/openapi.json` names the public reference page for each operation.

## General conventions

- **Context prefix:** Self-hosted instances serve under `<base>/rest/api/...` (with `/wiki` when using a `/wiki` context path). Sophidora uses `/wiki/rest/api/...` (Decision 3).
- **Authentication:** HTTP Basic (email and API token) and Bearer Personal Access Tokens (`Authorization: Bearer <token>`).
- **Offset pagination:** Lists accept `start` (0-based, default 0) and `limit` (default 25, capped at 250) and return `{ results, start, limit, size, _links }`. `_links.next` is present when more items follow.
- **Expansion:** `expand` is a comma-separated list of dot-separated property paths (such as `body.storage,version,space,ancestors,history,metadata.labels,children.page,restrictions.read,restrictions.update`).
- **Errors:** JSON with `{ statusCode, message, data }`.

## Spaces

- `GET /rest/api/space`: lists spaces with optional `spaceKey` (repeatable or comma-separated), `type` (`global`, `personal`), `status` (`current`, `archived`), `expand` (`description.plain`, `homepage`), `start`, `limit`.
- `POST /rest/api/space`: creates a global space from `{ key, name, description: { plain: { value, representation: "plain" } } }` and returns the created space (`200 OK`).
- `GET /rest/api/space/{spaceKey}`: returns one space by key (case-insensitive) with optional `expand`.
- `GET /rest/api/space/{spaceKey}/content`: returns content in the space grouped by type (`{ page: { results, start, limit, size, _links }, _links }`), supporting `depth` (`all`, `root`), `expand`, `start`, `limit`.

## Content (pages)

- `GET /rest/api/content`: lists content with `type` (`page`), `spaceKey`, `title`, `status` (`current`, `archived`, `trashed`, default `current`), `expand`, `start`, `limit`.
- `POST /rest/api/content`: creates a page from `{ type: "page", title, space: { key }, status?, ancestors?: [{ id }], body: { storage: { value, representation: "storage" } } }` and returns the created page (`200 OK`).
- `GET /rest/api/content/{id}`: returns one page with optional `status`, `version`, and `expand`.
- `PUT /rest/api/content/{id}`: updates a page with `{ id?, type: "page", title, status?, space?, ancestors?, body: { storage: { value, representation: "storage" } }, version: { number, message?, minorEdit? } }`. `version.number` must be one greater than the current version (`409` otherwise). Returns the updated page (`200 OK`).
- `DELETE /rest/api/content/{id}`: moves a current page to the trash (`204 No Content`). With `status=trashed`, permanently purges a trashed page (`204 No Content`).

## Children, attachments, labels, history, versions, and restrictions

- `GET /rest/api/content/{id}/child/page`: lists direct child pages in tree order (`expand`, `start`, `limit`).
- `GET /rest/api/content/{id}/child/attachment`: lists current attachments on a page (`filename`, `mediaType`, `start`, `limit`, `expand`).
- `GET /rest/api/content/{id}/label`: lists labels on a page (`prefix`, `start`, `limit`).
- `GET /rest/api/content/{id}/history`: returns `{ latest, createdBy, createdDate, lastUpdated, previousVersion?, nextVersion?, _links }` with optional `expand`.
- `GET /rest/api/content/{id}/version`: lists versions of a page newest-first (`start`, `limit`, `expand`).
- `GET /rest/api/content/{id}/restriction`: returns paginated restriction objects for `read` and `update` operations (`start`, `limit`, `expand`).
- `GET /rest/api/content/{id}/restriction/byOperation`: returns restrictions keyed by operation (`{ read: ..., update: ..., _links }`) with optional `expand`.
