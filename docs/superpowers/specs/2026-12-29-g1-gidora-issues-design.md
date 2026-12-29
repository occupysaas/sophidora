# G1: Gidora issues on pages

Status: approved by maintainer (2026-12-29).
Issue: [#22](https://github.com/occupysaas/sophidora/issues/22)
Branch: `g1-gidora-issues`

## Goal

When someone pastes a link to a Gidora issue onto a Sophidora page, readers see its key, title, and status as they themselves are allowed to see it in Gidora. People can also add a "Gidora issues" block that runs a JQL search and shows a live table of matching issues.

## Provenance

Gidora (`https://github.com/occupysaas/gidora`, Apache-2.0, commit `761cc5bc9863c8d383eccb28ec3ac216fa83b85d`) already exposes OAuth 2.0 Authorization Code + PKCE (`S256`) with `/.well-known/oauth-authorization-server`, confidential clients, `read:jira-work offline_access` scopes, refresh token rotation, `/oauth/revoke`, and Jira Cloud v3 issue/search endpoints (`/rest/api/3/issue/{key}`, `/rest/api/3/search/jql`).

## Open decision: how the two servers trust each other on behalf of a person

| Option | For | Against |
|---|---|---|
| **Per-user OAuth 2.0 (Authorization Code + PKCE) against Gidora's existing OAuth server (chosen)** | Enforces exact per-reader Gidora permissions with zero impersonation risk; works even when Sophidora and Gidora do not share an OIDC IdP; uses Gidora's built-in `read:jira-work offline_access` flow and user-revocable grants | Each user clicks "Connect Gidora" once |
| Shared service account / server-to-server admin token | Zero per-user setup | Breaks per-reader access control — could leak restricted Gidora issues to Sophidora readers who cannot see them |
| Shared HMAC / JWT assertion asserting user email | Seamless if both servers share user emails | Requires new custom trust protocol in Gidora, fragile on email mismatch, and higher blast radius if the signing key leaks |

**Chosen design:**
1. **Server configuration (administrator):**
   - `SOPHIDORA_GIDORA_URL` — base URL of the trusted Gidora server (e.g. `https://tracker.example.org`), trimmed of trailing slash. When unset, Gidora integration is off and links remain plain links.
   - `SOPHIDORA_GIDORA_CLIENT_ID` and `SOPHIDORA_GIDORA_CLIENT_SECRET` — confidential OAuth program registered in Gidora's **OAuth programs** settings with redirect URI `<SOPHIDORA_URL>/api/sophidora/1/gidora/callback` and scopes `read:jira-work offline_access`.
   - `SOPHIDORA_GIDORA_TOKEN_KEY` — 32-byte base64 or hex key used to encrypt stored OAuth access and refresh tokens at rest with AES-256-GCM (documented under **Secrets** in `docs/security.md`). If `SOPHIDORA_GIDORA_URL` is set without `SOPHIDORA_URL`, client credentials, or a valid key (or vice versa), startup fails fast with a clear configuration error.
2. **Per-user OAuth flow:**
   - `GET /api/sophidora/1/gidora/connect` requires a browser session, generates a random `state`, browser binding cookie (`HttpOnly`, `SameSite=Lax`), and PKCE `code_verifier` (`S256`), stores the SHA-256 state hash and AES-256-GCM encrypted verifier in `gidora_oauth_states` tied to the current Sophidora `users.id`, discovers Gidora endpoints via `/.well-known/oauth-authorization-server` (verifying `issuer` matches `SOPHIDORA_GIDORA_URL` and all endpoints share its origin), and redirects the browser to Gidora's `/oauth/authorize`.
   - `GET /api/sophidora/1/gidora/callback` requires the same browser session and binding cookie, validates `state`, `iss`, and `user_id` ownership atomically (`DELETE ... RETURNING`), exchanges `code` + `code_verifier` at Gidora's `/oauth/token` using HTTP Basic auth (`client_id:client_secret`), and stores encrypted access + refresh tokens for that user in `gidora_tokens`.
   - `DELETE /api/sophidora/1/gidora/connection` revokes the refresh token at Gidora's `/oauth/revoke` and deletes the local row. Deactivating a user also deletes their stored Gidora tokens and pending states.
3. **Serialized refresh & strict viewer isolation:**
   - Gidora rotates refresh tokens on every renewal and revokes the entire grant on reuse (`gidora/docs/oauth.md`). One request claims the renewal in that user's `gidora_tokens` row (`renewing_until`), asks Gidora without holding a database connection, and saves the rotated refresh token, also if the reader has left. The others wait for it. Only `invalid_grant` ends the connection.
   - **Never share cached issue data across users:** every issue fetch uses the requesting viewer's own Gidora access token. If the viewer has not connected Gidora (or their grant was revoked), the endpoint signals `connected: false` and the UI shows the link/block with a "Connect Gidora" button. If Gidora does not return an issue for the viewer, the UI displays the issue key with "This issue doesn't exist, or you can't see it" (matching E5's hidden-page link rule).
4. **Outbound HTTP / SSRF hardening:**
   - Outbound requests ONLY talk to `SOPHIDORA_GIDORA_URL` (never arbitrary hostnames from page content).
   - Disallow all redirects (`CheckRedirect` returns `http.ErrUseLastResponse`), enforce a strict 10-second timeout, and cap response bodies at 2 MiB.
   - Validate issue keys strictly (`^[A-Z][A-Z0-9_]*-[1-9][0-9]*$`) and validate JQL length (max 1000 chars) and result limit (`1..50`, default `20`).

## Storage

New forward-only migration `0021_gidora.sql`:

- `gidora_oauth_states`: `(state_hash bytea PRIMARY KEY, user_id uuid NOT NULL REFERENCES users ON DELETE CASCADE, verifier_enc bytea NOT NULL, return_to text NOT NULL, expires_at timestamptz NOT NULL)` — single-use, purged on use/expiry.
- `gidora_tokens`: `(user_id uuid PRIMARY KEY REFERENCES users ON DELETE CASCADE, access_enc bytea NOT NULL, refresh_enc bytea NOT NULL, expires_at timestamptz NOT NULL, updated_at timestamptz NOT NULL DEFAULT now())`.

## Document representation (never drop content)

- **Inline issue link:** Pasting a URL matching `<SOPHIDORA_GIDORA_URL>/browse/<KEY>` or `<SOPHIDORA_GIDORA_URL>/issues/<KEY>` creates a standard link preserving its `href`. When viewed (with Gidora enabled), the page batches visible Gidora issue keys in one `POST /api/sophidora/1/gidora/issues` lookup and renders each link as a pill with its key, summary, and status badge (or a clean fallback when unconnected/unavailable). Imported Confluence `jira` macros with a `key` parameter render as the same live pill when Gidora is enabled, and remain `details.page-unknown` when Gidora is off.
- **Gidora issues search block:** Stored as a `macro` node (`name: "jira"`, parameters `jqlQuery`, `maximumIssues`, optional `columns` — matching the E3/I5 macro model so no migration is needed for existing documents and imported Confluence Jira filter macros render live automatically when Gidora is enabled).

## API surface (`/api/sophidora/1/gidora/*`)

Hand-written in `api/openapi.json` (no `x-source`, internal `/api/sophidora/1` paths):
- `GET /api/sophidora/1/gidora/status` — `{ enabled, url, connected }` for the current signed-in user.
- `GET /api/sophidora/1/gidora/connect` — starts OAuth PKCE redirect (with safe same-origin `returnTo` validation).
- `GET /api/sophidora/1/gidora/callback` — completes OAuth exchange and redirects back to `returnTo`.
- `DELETE /api/sophidora/1/gidora/connection` — disconnects and revokes the user's Gidora grant.
- `POST /api/sophidora/1/gidora/issues` — batch-resolves up to 50 issue keys (`{ keys: [...] }`) as the current user via Gidora `/rest/api/3/search/jql` (`key IN (...)`, falling back to individual `/rest/api/3/issue/{key}` lookups if Gidora rejects an unknown key in a batch) and returns `{ connected, issues: { [key]: { key, summary, status, statusCategory, issueType, assignee, url } } }`. Keys the viewer cannot see are omitted (never leaked).
- `POST /api/sophidora/1/gidora/search` — runs a JQL query (`{ jql, limit }`) as the current user via Gidora `/rest/api/3/search/jql` and returns `{ connected, issues, hasMore }` (or structured Gidora JQL error on 400).

## In the interface

- **Pasted link:** Pasting a configured Gidora issue URL in `RichTextEditor` inserts the issue link; on the page it shows its live key, title, and status pill (with a connect prompt when unconnected, or unavailable notice when restricted/missing).
- **Add block → "Gidora issues":** Opens a small non-click-outside modal (`AppDialog`, per `docs/agents.md#uiux-guidelines`) asking for JQL query and max issues (1–50); renders a responsive table with loader, issue links, status badges, and empty/error/connect states. Existing blocks can be edited or removed from `BlockTools`.
- **Account page:** Shows the user's Gidora connection state when Gidora is enabled, with Connect / Disconnect controls.
- Translated in all 5 locales (`en`, `de`, `fr`, `pt-BR`, `he`), keyboard navigable, light + dark contrast, RTL clean.

## Out of scope

- Creating or editing Gidora issues from Sophidora (explicitly out of scope in the brief).
- Showing Sophidora pages inside Gidora (separate item G2).

## Checks

- Go tests (`go test -race ./internal/gidora/... ./internal/server/... ./internal/store/...`) using an in-process fake Gidora OAuth + Jira v3 HTTP server: PKCE S256 verification, `state`/`iss`/cookie/cross-user mismatch rejection, open-redirect rejection on `returnTo`, concurrent token refresh serialization, token encryption at rest, batch issue lookup, JQL search, SSRF/redirect blocking, `TestContract`, `TestNothingHiddenLeaks`, AND **unauthorized tests** (unauthenticated caller → 401; User B never receives User A's tokens or restricted issues; unconnected user gets `connected: false`).
- Second independent security review of OAuth, token storage, and access checks (`docs/agents.md`).
- Web unit tests, `check:locales`, `check:licenses`, `typecheck`, and Playwright E2E (`desktop` + `phone`) against a fake Gidora server.
