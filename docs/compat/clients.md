# Programs written for Confluence

What works with real programs that nobody changed for us. CI runs the scripts in
[compat/clients](../../compat/clients) with every pull request.

Give these programs the address of your server with `/wiki` at its end, your email address, and an API
token. There is no page for tokens yet, so make one with `curl`. The second line waits for your password:

```bash
url=https://wiki.example.com
read -rs password
jq -n --arg p "$password" '{email: "ada@example.com", password: $p}' |
  curl -c cookies -H 'Content-Type: application/json' -d @- "$url/api/sophidora/1/session"
curl -b cookies -H 'Content-Type: application/json' -d '{"name":"md2conf"}' "$url/api/sophidora/1/tokens"
rm cookies
```

The answer has the `token`, which is shown only this once.

## md2conf 0.6.7

[md2conf](https://github.com/hunyadi/md2conf) (MIT) publishes a folder of Markdown files.

```bash
CONFLUENCE_API_KEY=… python3 -m md2conf docs --api-url https://wiki.example.com/wiki/ \
  -d wiki.example.com -u ada@example.com -s DOCS
```

| | |
|---|---|
| Publishing a folder: pages and their tree, links between them, tables, code, pictures and labels | Works |
| Publishing again | Works. Only what changed gets a new version |
| Publishing over a change that someone made by hand | Works. The change is in the history |
| Publishing one file below a page, with `-r` | Works |
| A server with only one space | Fails before it does anything: it needs a list of spaces with a second part. Add another space |
| Diagrams, formulas, comments, `--api-version v1` | Not tried |

It publishes minor edits, so the people who watch a page don't hear of them.

## mark 17.5.0

[mark](https://github.com/kovetskiy/mark) (Apache-2.0) publishes Markdown files, too. It finds and writes
spaces and pages through version 1 of the API (`/wiki/rest/api`).

| | |
|---|---|
| Logging in, `mark doctor` with or without a space, `--compile-only` | Works |
| `mark publish`: creating and updating pages, labels | Works |
| Blog posts (`Type: blogpost`), archiving or restricting pages from headers | Not supported: version 1 only handles pages and reads restrictions |

## Trying it yourself

The scripts need an administrator made for this, on a server that isn't used for anything else. They leave
two archived spaces behind.

```bash
export SOPHIDORA_URL=http://127.0.0.1:8080 COMPAT_EMAIL=ada@example.com COMPAT_PASSWORD=…
./compat/clients/md2conf.sh
./compat/clients/mark.sh
```

A script prints `ok` for what works and `missing` for what can't work yet. It fails when either changes.

## Adding a program

Its licence must be an open one, and it stays outside of what we distribute. Learn what it needs from its
own documentation and from the requests it sends, not from its code. Fix its version and its checksum.
