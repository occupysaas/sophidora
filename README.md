# Sophidora

An open-source team wiki, made to work with programs written for Confluence. It
is an independent clean-room project, not affiliated with Atlassian: see
[CLEAN_ROOM.md](CLEAN_ROOM.md).

**Status:** early. You can write pages in spaces, compare their versions and
restore them. Files, comments and search are still missing. The [roadmap](docs/paths/README.md) says what comes next.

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
