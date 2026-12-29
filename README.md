# Sophidora

An open-source team wiki, made to work with programs written for Confluence. It
is an independent clean-room project, not affiliated with Atlassian: see
[CLEAN_ROOM.md](CLEAN_ROOM.md).

**Status:** early, and not ready to rely on: see the [known gaps](docs/known-gaps.md). You can write pages in spaces, compare their versions and
restore them, with files and pictures on them, comment on a page or its text, and
search pages and file names. The [roadmap](docs/paths/README.md) says what comes next.
You can [vote for what comes after 0.1.0](https://github.com/occupysaas/sophidora/issues?q=is%3Aissue%20state%3Aopen%20label%3Aroadmap-vote).

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/page-dark.png">
  <img src="docs/images/page-light.png" alt="A page of a bike workshop's wiki about bleeding brakes, with labels, a panel, a table, a text that someone commented on, and the tree of pages at the side">
</picture>

<details>
<summary>More screenshots</summary>

![The editor, with a toolbar for text, lists, links, pictures and tables](docs/images/editor.png)
![The history of a page, with the words marked that changed between two versions](docs/images/history.png)
![A comment on some words of a page, with buttons to reply and to resolve it](docs/images/comment.png)
![Search results for "brake", with fields for label, space, person and dates](docs/images/search.png)

</details>

## Try it

The [quickstart](docs/quickstart.md) goes from here to your first page and API token. With Docker or Podman and Compose:

```bash
docker compose up -d --build
docker compose run --rm sophidora add-user -email you@example.com -name "Your name" -admin
```

Then open <http://127.0.0.1:8080>. `docker compose run --rm sophidora help` lists
the settings, including single sign-on and email.

Before others can reach it, read [Running Sophidora safely](docs/security.md). It also says how to lock
someone out who leaves.

To [move a Confluence space](docs/import-from-confluence.md), export it as XML, with comments. Administrators can then upload, check and
import the file on the page "Import from Confluence". An upload can have up to 2048 MiB:
`SOPHIDORA_IMPORT_MB` changes that, and 0 turns uploads off. Larger files can be put into
the folder that `SOPHIDORA_IMPORT_DIR` names, which is a volume with Compose. Without that
setting, nobody can import on the site. The folder also holds the temporary files of an
import, and exports stay in it until someone deletes them there.

The same works with commands. This checks a file and changes nothing:

```bash
docker compose run --rm --no-deps -v ./export.zip:/export.zip:ro sophidora check-export -file /export.zip
```

To copy its spaces with their pages, history, files and comments, name the account that gets them.
Groups of the same name here get access at once. People get it when an administrator
matches them on the page "Imported people":

```bash
docker compose run --rm -v ./export.zip:/export.zip:ro sophidora import -file /export.zip -owner you@example.com
```

## Where files are stored

Files on pages are in the database, so a backup of it is complete. One can have up to
100 MiB: `SOPHIDORA_FILE_MB` changes that, and 0 turns files off. A proxy in front of
Sophidora may have a lower limit of its own.

Files can also go to a bucket of any service with the Amazon S3 REST API. Set its address
in `SOPHIDORA_S3_URL`, such as `https://s3.example.com/bucket` or
`https://bucket.s3.example.com`, with `SOPHIDORA_S3_REGION`, `SOPHIDORA_S3_ACCESS_KEY` and
`SOPHIDORA_S3_SECRET_KEY`. New files still arrive in the database, and the server moves
them a moment later, like those that were there before. There is no way back yet.

To back up both, copy the database first and then the bucket. A file that nothing uses any
more stays for 7 days (`SOPHIDORA_S3_KEEP_DAYS`), so the bucket has every file that a copy
of the database from those days names.

## Connecting to Gidora

To show live Gidora issue titles, statuses and JQL search tables on pages (strictly under each
reader's own Gidora permissions), register a confidential OAuth program in Gidora's **OAuth
programs** settings with redirect URI `<SOPHIDORA_URL>/api/sophidora/1/gidora/callback` and
scopes `read:jira-work offline_access`, then set:

- `SOPHIDORA_URL` — Sophidora's public address
- `SOPHIDORA_GIDORA_URL` — Gidora's base URL (e.g. `https://tracker.example.org`)
- `SOPHIDORA_GIDORA_CLIENT_ID` and `SOPHIDORA_GIDORA_CLIENT_SECRET` — from Gidora
- `SOPHIDORA_GIDORA_TOKEN_KEY` — 32-byte key in hex or base64 (e.g. `openssl rand -base64 32`) to encrypt stored per-user OAuth tokens at rest; see [Running Sophidora safely](docs/security.md#secrets)

Each person connects once from a page or from their Account page and can disconnect at any time.

## Upgrade

Make a backup first. Sophidora changes the database when a new version starts, and an older
version then refuses to use it. With Docker Compose, in the folder that has `compose.yaml`:

```bash
docker compose exec -T db pg_dump -U sophidora -Fc sophidora > sophidora.dump
docker compose stop sophidora
```

Then get the new version: `compose.yaml` from its [release](https://github.com/occupysaas/sophidora/releases),
with the version in `.env`, or `git pull` in a copy of the repository. Start it with the command that you
started with, such as `docker compose up -d`. Accounts, sessions and API tokens keep working.

## Restore a backup

This brings back a backup made as [above](#upgrade), on this computer or another. Use the
version that it is from, or a newer one. In a new, empty folder, put its `compose.yaml` and
your `.env`. If this computer had a Sophidora before, `docker compose down -v` removes it
**with all its data**. Then fill the empty database before Sophidora starts:

```bash
docker compose up -d --wait db
docker compose exec -T db pg_restore -U sophidora -d sophidora --exit-on-error < sophidora.dump
docker compose up -d
```

Everyone signs in as before. The backup is only complete if your files are in the database:
see [above](#where-files-are-stored) for a bucket. CI checks an upgrade and a restore on every change.

## Develop

You need Go, Node.js 26 and PostgreSQL 18 or later.

```bash
export SOPHIDORA_DATABASE_URL=postgres://postgres:secret@127.0.0.1:5432/sophidora
(cd web && npm ci && npm run build)
go run ./cmd/sophidora        # the server, with the built web app
(cd web && npm run dev)       # the web app alone, updated while you edit
```

The Go tests need `SOPHIDORA_TEST_DATABASE_URL`, a server where they may create
databases. The full suite runs in GitHub Actions. [Contributing](CONTRIBUTING.md)
says how to take part.

## Licence

[Apache 2.0](LICENSE). See [NOTICE](NOTICE) for what comes from other projects.
