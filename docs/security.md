# Running Sophidora safely

This is how to run Sophidora so other people can reach it. Report a security problem
as [SECURITY.md](../SECURITY.md) describes.

## Before others use it

- **HTTPS.** Sophidora itself speaks only HTTP. Put a proxy in front that has a certificate, and
  don't publish Sophidora's own port to other computers. `compose.yaml` publishes it only to
  the computer it runs on.
- **`SOPHIDORA_URL`.** Set it to the address that people use, such as `https://wiki.example.com`.
  Then cookies only travel over HTTPS, and browsers never use the site without it for a year.
  Links in emails also need it.
- **`SOPHIDORA_PROXIES`.** Name your proxy's network, or the limits for sign-in attempts can't tell
  visitors apart.
- **The database.** Only Sophidora should reach it. If it is on another computer, add
  `sslmode=verify-full` to `SOPHIDORA_DATABASE_URL`, so that nobody on the way can read it or
  pretend to be it.

A proxy needs little. This is all for [Caddy](https://caddyserver.com), which gets a
certificate by itself:

```
wiki.example.com {
	reverse_proxy 127.0.0.1:8080
}
```

## Secrets

- Give settings such as `SOPHIDORA_SMTP_PASSWORD`, `SOPHIDORA_GIDORA_CLIENT_SECRET` and
  `SOPHIDORA_GIDORA_TOKEN_KEY` in a file `.env` that only you can read (`chmod 600 .env`), not on
  the command line, where others on the computer can see them.
- `SOPHIDORA_GIDORA_TOKEN_KEY` is a 32-byte key (64 hex digits or base64) that encrypts each
  person's stored Gidora OAuth access and refresh tokens with AES-256-GCM. Generate it with a
  cryptographic source such as `openssl rand -base64 32`. Keep a copy with your backups; if you
  replace the key, people will need to connect Gidora again.
- Passwords and API tokens are stored only as hashes. A copy of the database still has
  everything that people wrote. Encrypt backups and keep them on another computer.
- Exports of Confluence have the pages of a whole space. Delete them from the page "Import from
  Confluence" once they are imported.

## Who can do what

- Give administrator rights to few people. They see every space and page.
- A new space is open to everyone who is signed in, unless whoever makes it chooses otherwise.
- A restriction on a page also holds for the pages below it. The titles of hidden pages and the
  keys of hidden spaces can still be guessed: a new one can't have the same.

## When someone leaves, or a password has leaked

With Docker Compose, put `docker compose run --rm` before `sophidora`:

```bash
sophidora deactivate-user -email kim@example.com             # ends sessions and API tokens
sophidora set-password -email kim@example.com -revoke-tokens # a new password, and nothing old works
```

Their pages stay. With single sign-on, deactivate them here too: someone who is signed in already
stays signed in for up to 30 days.

## Updates

Watch the repository's releases on GitHub to hear of new versions, and make a
[backup](../README.md#upgrade) before each update.
