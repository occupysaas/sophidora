# F2: Server and app skeleton

Status: built (2026-12-28). The maintainer asked for the work to go ahead without separate
approvals of the spec and the plan, so this page is both.

## Goal

Start Sophidora, sign in and see an empty app, on a foundation that later items build on.

## Approaches

- **Fork Gidora and delete the issue tracker.** Its hundred migrations and Jira error format
  would stay.
- **Trim Gidora's foundation again.** Repeats what Servidora's F4 did the same day.
- **Copy Servidora's skeleton (chosen).** It is Gidora's foundation at commit
  `8fbdf5e2f5da44d9308af10e8fd3e19bff8441af`, already trimmed, with one fresh migration.
  Copied at `af3b5e9e706ef4a7d9b579605fd4cca0c76185c5`, before its table engine.

## Which packages come across

| Now | Waits for |
|---|---|
| `internal/store`, `internal/auth`, `internal/mail`, `internal/server`, `internal/httpapi` | |
| `web/`: theme, font, dialogs, menus, forms, sign-in, five languages | |
| CI: Go, web, browser and image jobs, sign-off, weekly security check | |
| | Files and S3 storage: P4 |
| | Groups: A1 |
| | Rich-text editor: E1 |
| | Notifications: N1 |
| | Releases: R1 |

## Changes from Servidora

- Name, wordmark, texts and settings (`SOPHIDORA_...`).
- Unknown paths under `/wiki/api` and `/wiki/rest` answer 404 in JSON.

## How a fix reaches the other repositories

[NOTICE](../../../NOTICE) records the source commits. Whoever fixes shared code checks the
siblings and says so in the pull request. The template asks.

## Checks

The copied tests: sessions, tokens, requests from other sites, limits on wrong passwords and
forged provider answers; browser tests on a desktop and a phone in English, German and Hebrew;
and the image, built, started with `compose.yaml`, signed in to and restarted.
