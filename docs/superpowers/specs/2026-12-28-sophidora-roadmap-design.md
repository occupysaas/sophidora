# Sophidora: roadmap design

Status: draft for maintainer approval (2026-12-28).

## Intent

Sophidora is an open-source team wiki that programs written for Confluence can use, and that a self-hosted Confluence team can move to.

Atlassian sold its last new self-hosted Confluence licences on March 30, 2026, and those sites become read-only on March 28, 2029 (https://www.atlassian.com/licensing/data-center-end-of-life). Teams that want to keep their own server need somewhere to go. Gidora covers the same teams' issues.

## Decisions

- **Start from Gidora.** Same stack (Go, PostgreSQL, Vue, TypeScript, ProseMirror) and already has accounts, single sign-on, email, files, languages, CI and releases. F2 copies it at one recorded commit.
- **Compatible from the start.** Spaces and pages are served on the Confluence Cloud v2 API's paths. Our own operations go under `/api/sophidora/1/`, as Gidora does with `/rest/gidora/1/`.
- **Write the contract by hand.** Gidora generates its contract from Atlassian's Jira description, which is Apache-2.0. The Confluence v2 description names no licence, so its file and text can't be copied into this repository.
- **Target v2, not v1.** `swagger.v3.json` describes the old v1 Cloud API. Several projects report that its page and space calls have failed with "410 Gone" since late December 2026. Self-hosted Confluence has its own API, which is item C2.
- **Never drop content.** Whatever the editor or importer doesn't know is kept, shown as a labelled placeholder and listed in the import report.

## Release 0.1.0

28 of the 36 items make up 0.1.0. The [roadmap](../../paths/README.md) marks them.

## Not planned for 0.1.0

- Whiteboards, databases and slides
- Live editing by several people at once
- Running add-ons made for Confluence
- Importing from Confluence Cloud

## The longest chain

This order decides how soon 0.1.0 can ship, whatever the number of people:

F1 → F2 → F4 → P1 → P2 → P3 → I2 → I3 → I7 → R3

Give these items to the most available person first. Everything else can run beside them.

## Every plan keeps the same shape

1. Review Atlassian's public changelog since the last plan, where the item is about compatibility.
2. Observe or read the permitted sources in `CLEAN_ROOM.md`, and record what you learned in your own words in `docs/compat/observations/`.
3. Storage, through a forward-only migration with an upgrade test.
4. API operations, with the source of each.
5. Behavior, with access checks on every read path.
6. Interface, translated and usable by keyboard.
7. Tests, including one with someone who isn't allowed.
8. Documentation, decisions and known gaps.

## Risks

- **Copied code drifts from its sibling.** A security fix in one project must reach the other. F2 or F4 records the source commit, and security fixes name the sibling repositories to check.
- **Too many projects at once.** Gidora is at release candidate 3. Its remaining release items come before new items here.
- **Agents agree with each other.** The reviewer of a task is never the model that wrote it.
