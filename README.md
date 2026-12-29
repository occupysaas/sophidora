# Sophidora

An open-source team wiki, made to work with programs written for Confluence. It
is an independent clean-room project, not affiliated with Atlassian: see
[CLEAN_ROOM.md](CLEAN_ROOM.md).

**Status:** early. You can write pages in spaces, compare their versions and
restore them, with files and pictures on them, and comment on a page or its text.
Search is still missing. The [roadmap](docs/paths/README.md) says what comes next.

## Try it

With Docker or Podman and Compose:

```bash
docker compose up -d --build
docker compose run --rm sophidora add-user -email you@example.com -name "Your name" -admin
```

Then open <http://127.0.0.1:8080>. `docker compose run --rm sophidora help` lists
the settings, including single sign-on and email.

To see what of a Confluence space could move, export it as XML and check the
file. This changes nothing:

```bash
docker compose run --rm --no-deps -v ./export.zip:/export.zip:ro sophidora check-export -file /export.zip
```

To copy its spaces and pages with their history, name the account that gets them.
Groups of the same name here get access at once. People get it when an administrator
matches them on the page "Imported people". Files and comments can't be imported yet:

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
