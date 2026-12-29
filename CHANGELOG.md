# Changelog

Each release has a part here, headed by its version such as `## 0.1.0`. It is the start of the
release's text. [Releasing](RELEASING.md) says how.

## 0.1.0-rc.1

The first preview of Sophidora, a team wiki that you host yourself. Try it, but don't rely on it
yet: read the [known gaps](docs/known-gaps.md) first, and make backups. The
[quickstart](docs/quickstart.md) takes a few minutes.

- **Spaces and pages:** a tree of pages that you can move, copy, archive and bring back from the
  trash, with labels and templates.
- **An editor** with tables, columns, panels, code, files, pictures, links to pages and mentions. It
  keeps a draft while you write, and warns if someone else published first.
- **History:** compare the versions of a page, and restore one.
- **Comments** on a page or on some of its words. They can be answered and resolved.
- **Search** in pages and file names, with filters or a query language that is like Confluence's.
- **Permissions** for people and groups in each space, and restrictions on single pages.
- **Notifications** on the site and by email about pages and spaces that you watch, and mentions.
- **Moving from Confluence:** [import a space](docs/import-from-confluence.md) from its XML export,
  with history, files, comments, labels and permissions. This was tried with a small export of
  Confluence Cloud. **An export of self-hosted Confluence has never been tried:**
  [you can help](https://github.com/occupysaas/sophidora/issues/89).
- **An API for programs written for Confluence:** version 2 as in Confluence Cloud, and parts of
  version 1. [md2conf and mark](docs/compat/clients.md) are tested unchanged.
- **[Gidora](https://github.com/occupysaas/gidora) issues** on pages, as links with their status and as
  tables. Everyone sees only what they may see in Gidora.
- **Sign-in** with a password or an OpenID Connect provider. API tokens for programs.
- **Five languages:** English, German, French, Brazilian Portuguese and Hebrew, with right-to-left
  layouts. A light and a dark theme.
- **Files** in the database or in a bucket with the Amazon S3 API.

Nobody but the author of most of the code has [reviewed its security](docs/reviews/2026-12-29-security.md)
yet. Read [Running Sophidora safely](docs/security.md) before others can reach it.
