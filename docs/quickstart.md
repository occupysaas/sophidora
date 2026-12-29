# Quickstart

You need Docker or Podman with Compose. This runs Sophidora on your own computer, where nobody else
can reach it.

## 1. Start it

```bash
git clone https://github.com/occupysaas/sophidora.git
cd sophidora
docker compose up -d --build
docker compose run --rm sophidora add-user -email you@example.com -name "Your name" -admin
```

The last command asks for a password of at least 12 characters. Then open <http://127.0.0.1:8080> and
sign in.

To run a published version instead of building one, follow the instructions in its
[release](https://github.com/occupysaas/sophidora/releases).

## 2. Write a page

Choose **Spaces**, then **Create space**, and give it a name and a key such as `DOCS`. It gets a home
page. Choose **Create page** for the next one. Your draft is saved while you write, and others see the
page once you choose **Publish**.

Everyone who is signed in can work in a new space, unless you choose **Only I can see it**.

## 3. Add people

```bash
docker compose run --rm sophidora add-user -email kim@example.com -name "Kim Lind"
```

## 4. Bring a space from Confluence

[Moving from Confluence](import-from-confluence.md) says how to export a space and import it.

## 5. Connect a program

Programs sign in with an API token. There is no page for them yet. This makes one with `curl` and `jq`,
and saves it in a file that only you can read. The second line waits for your password:

```bash
site=http://127.0.0.1:8080
read -rs password
umask 077
jq -n --arg p "$password" '{email: "you@example.com", password: $p}' |
  curl -fsS -o /dev/null -c cookies -H 'Content-Type: application/json' -d @- "$site/api/sophidora/1/session"
curl -fsS -b cookies -H 'Content-Type: application/json' -d '{"name":"Quickstart"}' "$site/api/sophidora/1/tokens" |
  jq -r .token > sophidora-token
rm cookies; unset password
```

This lists your pages:

```bash
curl -fsS -H "Authorization: Bearer $(cat sophidora-token)" "$site/wiki/api/v2/pages" | jq -r '.results[].title'
```

[Programs written for Confluence](compat/clients.md) says which ones were tried, and what works.

## 6. Go further

- `docker compose run --rm sophidora help` lists the settings for email, single sign-on, your own
  address and more. Put them in a file called `.env`.
- Before others can reach it, read [Running Sophidora safely](security.md).
- [Upgrades and backups](../README.md#upgrade)
- [Issues from Gidora on pages](../README.md#connecting-to-gidora)
- [What doesn't work yet](known-gaps.md)

To delete it with all its data, run `docker compose down --volumes`.
