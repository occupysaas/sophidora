# C2: Compatible API for self-hosted programs — implementation plan

Status: approved (2026-12-29).
Spec: `docs/superpowers/specs/2026-12-29-c2-self-hosted-api-design.md`
Issue: [#32](https://github.com/occupysaas/sophidora/issues/32)
Branch: `c2-self-hosted-api`

> Every commit is signed off (`git commit -s`). A separate reviewer verifies the branch and access checks before opening the PR.

## Task 1 — Clean-room observation notes and decision update

- **Files:** `docs/compat/observations/2026-12-29-self-hosted-rest-api.md`, `docs/compat/decisions.md`
- **Steps:**
  1. Record self-hosted Data Center REST API paths, `expand` syntax, offset pagination (`start`, `limit`, `size`, `_links`), and status/error behaviors in our own words in `docs/compat/observations/2026-12-29-self-hosted-rest-api.md`.
  2. Record Decision 94 in `docs/compat/decisions.md` replacing Decision 83.

## Task 2 — Export reusable page/space write helpers and extend existing v1 attachment/label handlers

- **Files:** `internal/spaces/spaces.go`, `internal/pages/pages.go`, `internal/attachments/attachments.go`, `internal/attachments/compatible.go`, `internal/labels/labels.go`, `internal/labels/compatible.go`
- **Steps:**
  1. Extract reusable helpers in `internal/spaces` (`Create`) and `internal/pages` (`Create`, `Update`, `Delete`, `CheckTitle`, `CheckMessage`) so `internal/compat/server` delegates to them with zero duplicated business logic.
  2. Add `GET /wiki/rest/api/content/{id}/child/attachment` in `internal/attachments/compatible.go` (extending existing `PUT`/`POST` on the same path) with `filename`, `mediaType`, `start`, `limit`, `expand` support and `pages.CanSee`.
  3. Add `GET /wiki/rest/api/content/{id}/label` in `internal/labels/compatible.go` (extending existing `POST`/`DELETE` on the same path) with `prefix`, `start`, `limit` support and `pages.CanSee`.

## Task 3 — Implement `internal/compat/server`

- **Files:** `internal/compat/server/server.go`, `internal/compat/server/spaces.go`, `internal/compat/server/content.go`, `internal/compat/server/history.go`, `internal/compat/server/restrictions.go`, `internal/server/server.go`, `internal/server/server_test.go`
- **Interfaces:**
  - `type Service struct { DB *pgxpool.Pool; Origin func(*http.Request) string }`
  - `func (s *Service) Routes(mux *http.ServeMux, accounts *auth.Service)`
- **Routes:**
  - Spaces: `GET /wiki/rest/api/space`, `POST /wiki/rest/api/space`, `GET /wiki/rest/api/space/{spaceKey}`, `GET /wiki/rest/api/space/{spaceKey}/content`
  - Content: `GET /wiki/rest/api/content`, `POST /wiki/rest/api/content`, `GET /wiki/rest/api/content/{id}`, `PUT /wiki/rest/api/content/{id}`, `DELETE /wiki/rest/api/content/{id}`
  - Tree, history, versions: `GET /wiki/rest/api/content/{id}/child/page`, `GET /wiki/rest/api/content/{id}/history`, `GET /wiki/rest/api/content/{id}/version`
  - Restrictions: `GET /wiki/rest/api/content/{id}/restriction`, `GET /wiki/rest/api/content/{id}/restriction/byOperation`
- **Steps:**
  1. Implement offset pagination (`start`, `limit` default 25, max 250) and strict `expand` parsing.
  2. Implement spaces, content CRUD, children, history, versions, and restrictions delegating to `internal/access`, `internal/spaces`, `internal/pages`, and `internal/storageformat`.
  3. Wire `compat/server` in `internal/server/server.go` and add `../compat/server/*.go` to `declared()` in `internal/server/server_test.go`.

## Task 4 — OpenAPI contract, generated types, and mock handlers

- **Files:** `api/openapi.json`, `internal/api/types.gen.go`, `web/src/api/schema.d.ts`, `web/mock/handlers.ts`, `web/mock/server.test.ts`
- **Steps:**
  1. Hand-edit `api/openapi.json` adding all new operations (every `/wiki/...` op with `x-source` citing public self-hosted Confluence docs) and schemas.
  2. Run `cd api && npm ci && npm run generate` (Node >= 22.12) and `go generate ./...`.
  3. Add mock handlers in `web/mock/handlers.ts` and examples in `web/mock/server.test.ts`.
- **Verification:** `cd web && npm run typecheck && npm test`.

## Task 5 — Integration, access, leak, Bearer auth, and `mark` client verification

- **Files:** `internal/server/compat_v1_test.go`, `internal/server/access_test.go`, `internal/server/leaks_test.go`, `internal/server/compatible_test.go`, `compat/clients/mark.sh`, `docs/compat/clients.md`, `docs/known-gaps.md`
- **Steps:**
  1. Add comprehensive Postgres integration tests in `internal/server/compat_v1_test.go` covering every endpoint, `expand` combination, offset pagination, `409` version conflicts, `400` on unsupported representations/types/params, Bearer PAT auth, and negative authorization tests (outsider -> 404, read-only -> 403, restricted ancestor -> 404, non-admin email redaction).
  2. Add every new `/content/{id}` operation to `requests` in `internal/server/access_test.go` and verify `TestNothingHiddenLeaks` checks every new `GET` endpoint (including space-key endpoints).
  3. Run unmodified `mark 17.5.0` against the running Sophidora server, inspect any request nuances via logging proxy, update `compat/clients/mark.sh`, `docs/compat/clients.md`, and `docs/known-gaps.md` with verified results.
  4. Run full local verification gate: DCO, `gofmt`, `go vet`, `go generate`, `go test -race -count=1 ./...`, `go-licenses`, web typecheck/tests, and `compat/clients/mark.sh` + `compat/clients/md2conf.sh`.
