# C2: Compatible API for self-hosted programs

Status: approved (2026-12-29).
Issue: [#32](https://github.com/occupysaas/sophidora/issues/32)
Branch: `c2-self-hosted-api`

## Goal

Scripts and automation written for self-hosted Confluence (Data Center / Server) work against Sophidora without being rewritten for Confluence Cloud's v2 API, while enforcing every space permission and page restriction that Sophidora already applies.

## Clean-room sources

Strictly permitted public sources per `CLEAN_ROOM.md`:
- Public documentation of self-hosted Confluence Data Center REST API (`https://developer.atlassian.com/server/confluence/rest/v9217/` and `https://developer.atlassian.com/server/confluence/confluence-rest-api-examples/`).
- No Atlassian OpenAPI/Swagger files or documentation text are copied; every endpoint contract is written by hand in `api/openapi.json` with `x-source` pointing to the public self-hosted documentation page.
- Observations of paths, parameters, status codes, and response shapes are recorded in our own words in `docs/compat/observations/2026-12-29-self-hosted-rest-api.md`.

## Maintainer decisions

Approved on [#32](https://github.com/occupysaas/sophidora/issues/32):
1. **Prefix:** `/wiki/rest/api/...` only, as decision 3 says. Scripts use `https://<host>/wiki` as their base address.
2. **Bearer tokens:** Supported on every path via `internal/auth/auth.go`; verified with explicit tests on the new `/wiki/rest/api/...` endpoints.
3. **Extend existing v1 paths:** C1, C3, and S2 already provide `GET /wiki/rest/api/user/current`, `GET /wiki/rest/api/search`, label mutations (`POST`/`DELETE /wiki/rest/api/content/{id}/label`), and file uploads/updates/downloads (`PUT`/`POST /wiki/rest/api/content/{id}/child/attachment`, `POST .../data`, `PUT .../{attachment}`, `GET .../download`). C2 extends those paths rather than duplicating them.
4. **Decision 94** replaces Decision 83 in `docs/compat/decisions.md` so version 1 also covers spaces, pages, history, versions, children, attachments listing, labels listing, and restrictions.

## Supported self-hosted paths (all under `/wiki/rest/api`)

| Area | New in C2 | Already on `main` (C1/C3/S2) |
|---|---|---|
| **Spaces** | `GET /space`, `POST /space`, `GET /space/{spaceKey}`, `GET /space/{spaceKey}/content` | — |
| **Pages / Content** | `GET /content`, `POST /content`, `GET /content/{id}`, `PUT /content/{id}`, `DELETE /content/{id}` | — |
| **Page Tree & History** | `GET /content/{id}/child/page`, `GET /content/{id}/history`, `GET /content/{id}/version` | — |
| **Attachments** | `GET /content/{id}/child/attachment` | `PUT`/`POST /content/{id}/child/attachment`, `POST .../data`, `PUT .../{attachment}`, `GET .../download` |
| **Labels** | `GET /content/{id}/label` | `POST`/`DELETE /content/{id}/label`, `DELETE .../label/{label}` |
| **Restrictions** | `GET /content/{id}/restriction`, `GET /content/{id}/restriction/byOperation` | — |
| **Current User & Search** | — | `GET /user/current`, `GET /search` |
| **Admin / Cluster / Audit / Blueprints** | Out of scope | — |

## Architecture (`internal/compat/server`)

- **Thin adapter, zero duplicate business logic:** `internal/compat/server` translates self-hosted request parameters, `expand` lists (`body.storage`, `version`, `space`, `ancestors`, `history`, `children.page`, `children.attachment`, `metadata.labels`, `restrictions.read`, `restrictions.update`), and offset pagination (`start`, `limit`, default 25, max 250) into calls against Sophidora's existing `spaces`, `pages`, `attachments`, `labels`, and `access` services/queries.
- `GET /wiki/rest/api/content/{id}/child/attachment` extends `internal/attachments/compatible.go` and `GET /wiki/rest/api/content/{id}/label` extends `internal/labels/compatible.go`.
- **Strict validation (Decision 8):**
  - Only `type=page` and `representation=storage` are accepted on content endpoints. Unsupported `type` (`blogpost`, `comment`) or unsupported body representation (`wiki`, `atlas_doc_format`, `view`) returns `400` JSON (`RestError` shape).
  - Unknown request fields (`httpapi.ReadKnownUpTo`) and unsupported query parameters or `expand` keys return `400`.
- **Conflict & access semantics (Decisions 9, 14, 17, 30, 31):**
  - Stale `version.number` on `PUT /content/{id}` returns `409 Conflict`.
  - Hidden space or restricted page returns `404 Not Found` (never leaks existence).
  - Visible resource without edit/delete/create/admin permission returns `403 Forbidden`.
  - Other people's email addresses in user objects (`version.by`, `history.createdBy`, restriction entries) are shown only to administrators and the person themselves (Decision 14).
  - Every read and write path reuses `internal/access` and `internal/pages` restriction checks verbatim.

## Contract and tests

- Every operation under `/wiki/rest/api/...` is written by hand in `api/openapi.json` with `x-source` pointing to the public self-hosted Confluence reference.
- `TestContract` in `internal/server/server_test.go` verifies 1:1 parity between `api/openapi.json` and registered routes, including `internal/compat/server`.
- Every new operation on `/content/{id}` is added to `requests` in `internal/server/access_test.go`.
- `TestNothingHiddenLeaks` in `internal/server/leaks_test.go` exercises every new `GET` endpoint (including space-key endpoints) to verify hidden spaces and pages never leak.
- Mock handlers and examples are added in `web/mock/handlers.ts` and `web/mock/server.test.ts`.
- Unmodified `mark 17.5.0` is verified against the new endpoints (`compat/clients/mark.sh` and `docs/compat/clients.md`).

## Out of scope

- Confluence administration endpoints, user/group management APIs, license/cluster/backup endpoints, blog posts, and `atlas_doc_format`/`wiki`/`view` body representations.
