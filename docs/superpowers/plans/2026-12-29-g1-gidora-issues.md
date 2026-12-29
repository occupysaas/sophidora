# G1: Gidora issues on pages — implementation plan

Status: approved by maintainer (2026-12-29).
Spec: `docs/superpowers/specs/2026-12-29-g1-gidora-issues-design.md`
Issue: [#22](https://github.com/occupysaas/sophidora/issues/22)
Branch: `g1-gidora-issues`

> Execute tasks in order after maintainer approval of both spec and plan. Every commit must be signed off (`git commit -s`). A different model must review each task, and OAuth/token/access code must receive a second independent review before opening the PR.

## Task 1 — Forward-only migration and token encryption helper

- **Files:** `internal/store/migrations/0021_gidora.sql`, `internal/gidora/crypto.go`, `internal/gidora/crypto_test.go`, `internal/store/store_test.go`
- **Interfaces:**
  - Tables `gidora_oauth_states` and `gidora_tokens` (`ON DELETE CASCADE` on `users(id)`).
  - `ParseKey(raw string) ([32]byte, error)`, `seal(key [32]byte, plaintext []byte) ([]byte, error)` and `open(key [32]byte, ciphertext []byte) ([]byte, error)` using AES-256-GCM with fresh random 12-byte nonces.
- **Steps:**
  1. Write tests for migration schema + cascade delete and for AES-256-GCM round-trip, tamper rejection, key parsing, and unique nonces.
  2. Add `0021_gidora.sql` and `internal/gidora/crypto.go`.
- **Verification:** `go test -race ./internal/store/... ./internal/gidora/...`.

## Task 2 — OpenAPI contract, generated types and mock handlers

- **Files:** `api/openapi.json`, `internal/api/types.gen.go`, `web/src/api/schema.d.ts`, `web/mock/data.ts`, `web/mock/handlers.ts`, `web/mock/server.test.ts`
- **Interfaces:**
  - `GET /api/sophidora/1/gidora/status`
  - `GET /api/sophidora/1/gidora/connect`
  - `GET /api/sophidora/1/gidora/callback`
  - `DELETE /api/sophidora/1/gidora/connection`
  - `POST /api/sophidora/1/gidora/issues`
  - `POST /api/sophidora/1/gidora/search`
- **Steps:**
  1. Hand-edit `api/openapi.json` (no `x-source` since `/api/sophidora/1/*`).
  2. Run `cd api && npm ci && npm run generate`.
  3. Add mock handlers and examples in `web/mock/handlers.ts` and `web/mock/server.test.ts`.
- **Verification:** `cd web && npm run typecheck && npm test`.

## Task 3 — Backend `internal/gidora` OAuth client, serialized refresh and issue/search proxy

- **Files:** `internal/gidora/gidora.go`, `internal/gidora/oauth.go`, `internal/gidora/client.go`, `internal/gidora/gidora_test.go`, `internal/auth/auth.go`, `internal/server/server.go`, `internal/server/server_test.go`, `internal/server/leaks_test.go`, `cmd/sophidora/main.go`, `compose.yaml`
- **Interfaces:**
  - `type Config struct { URL, ClientID, ClientSecret string; TokenKey [32]byte; HTTPClient *http.Client }`
  - `type Service struct { DB *pgxpool.Pool; Config Config; Origin string }`
  - `func (s *Service) Routes(mux *http.ServeMux, accounts *auth.Service) error`
  - Env vars in `cmd/sophidora/main.go` and `compose.yaml`: `SOPHIDORA_GIDORA_URL`, `SOPHIDORA_GIDORA_CLIENT_ID`, `SOPHIDORA_GIDORA_CLIENT_SECRET`, `SOPHIDORA_GIDORA_TOKEN_KEY`.
- **Steps:**
  1. Write tests with a fake Gidora server covering: discovery (`/.well-known/oauth-authorization-server`), PKCE `S256` connect + callback, `state`/`iss`/cookie/cross-user session rejection, `returnTo` open-redirect rejection, disconnect + `/oauth/revoke`, concurrent refresh lock (`FOR UPDATE`) preventing refresh-token reuse, batch issue lookup (up to 50 keys, strict key regex, unknown-key fallback), JQL search (limit 1..50, max 1000 chars), SSRF/redirect blocking, and full negative auth tests (anonymous → 401; User B cannot see User A's restricted Gidora issue; unconnected user → `connected: false`).
  2. Implement `internal/gidora/`, wire into `internal/server/server.go`, update `declared()` in `internal/server/server_test.go` for `TestContract` and `quiet` in `internal/server/leaks_test.go` for `TestNothingHiddenLeaks`, revoke stored tokens on user deactivation in `internal/auth/auth.go`, and wire config env vars in `cmd/sophidora/main.go` + `compose.yaml`.
- **Verification:** `go test -race ./internal/gidora/... ./internal/server/... ./cmd/sophidora/...`.

## Task 4 — Editor paste handling, Gidora issues block, Account setting and UI

- **Files:** `web/src/gidora/gidora.ts`, `web/src/gidora/gidora.test.ts`, `web/src/gidora/GidoraSetting.vue`, `web/src/richtext/blocks/blocks.ts`, `web/src/richtext/blocks/commands.ts`, `web/src/richtext/blocks/BlockTools.vue`, `web/src/richtext/blocks/GidoraIssuePill.vue`, `web/src/richtext/blocks/GidoraIssuesBlock.vue`, `web/src/richtext/blocks/GidoraBlockDialog.vue`, `web/src/richtext/RichTextEditor.vue`, `web/src/pages/DocumentView.ts`, `web/src/pages/AccountPage.vue`, `web/src/style.css`, `web/src/locales/{en,de,fr,pt-BR,he}.json`
- **Interfaces:**
  - Recognizes URLs matching `status.url` + `/browse/<KEY>` or `/issues/<KEY>`, batches issue lookups per rendered page, renders `GidoraIssuePill.vue` (key, title, status badge, fallback for unavailable/unconnected).
  - Adds "Gidora issues" entry to Add Block menu (when Gidora is enabled) opening `GidoraBlockDialog.vue` (small non-click-outside modal for JQL + max issues) backed by `macro` node `name: "jira"` (`jqlQuery`, `maximumIssues`) so Confluence imported Jira macros render live too.
  - Adds Gidora connection section to `AccountPage.vue` when enabled.
- **Steps:**
  1. Add UI strings to all 5 locale files (`en`, `de`, `fr`, `pt-BR`, `he`).
  2. Implement `web/src/gidora/gidora.ts` (status cache, batched key resolver, JQL runner, URL parser, connect/disconnect helpers) + unit tests.
  3. Build `GidoraIssuePill.vue`, `GidoraIssuesBlock.vue`, `GidoraBlockDialog.vue`, and `GidoraSetting.vue` following `docs/agents.md#uiux-guidelines` (loaders, keyboard accessibility, dark/light contrast, RTL).
  4. Wire rendering into `DocumentView.ts` and block creation/editing into `RichTextEditor.vue` and `BlockTools.vue`.
- **Verification:** `cd web && npm run typecheck && npm run check:locales && npm run check:licenses && npm test`.

## Task 5 — Browser E2E, docs, decisions, security guide and independent review

- **Files:** `web/e2e/gidora.spec.ts`, `docs/security.md`, `docs/compat/decisions.md`, `docs/known-gaps.md`, `README.md`
- **Steps:**
  1. Add Playwright E2E (`desktop` + `phone`) spinning up a lightweight local mock Gidora OAuth+API HTTP server: connect Gidora, paste an issue URL and verify live title/status, insert a Gidora issues JQL block and verify table rows, verify a second unconnected/unauthorized user sees only the connect prompt / unavailable placeholder and never User A's restricted issue.
  2. Document `SOPHIDORA_GIDORA_TOKEN_KEY` under **Secrets** in `docs/security.md`, document Gidora OAuth setup in `README.md`, record the per-user OAuth decisions (`94+`) in `docs/compat/decisions.md`, and update `docs/known-gaps.md`.
  3. Capture desktop + phone light/dark screenshots, run `./scripts/check-dco.sh origin/main HEAD`, complete full local verification + independent `@verifier` review before opening PR with `Closes #22`.
