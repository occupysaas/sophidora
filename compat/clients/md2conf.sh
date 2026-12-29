#!/usr/bin/env bash
# Runs the unmodified md2conf against a running Sophidora. See lib.sh for the
# settings. Needs bash, curl, jq, and Python 3.12 or 3.14 on Linux x86-64.
cd "$(dirname "$0")"
. ./lib.sh

python3 -m venv "$dir/venv"
"$dir/venv/bin/pip" install -q --disable-pip-version-check --only-binary=:all: --require-hashes -r md2conf.txt

md2conf() {
	alone CONFLUENCE_API_KEY="$token" "$dir/venv/bin/python" -m md2conf "$@" \
		--api-url "$SOPHIDORA_URL/wiki/" -d wiki.example.com -u "$COMPAT_EMAIL" -s "$key"
}

begin md2conf
cat >"$dir/docs/index.md" <<'MD'
# Handbook

Hello **world**, see [Brakes](brakes.md).

![dot](dot.png)
MD
cat >"$dir/docs/brakes.md" <<'MD'
---
tags: ["how-to", "safety"]
---
# Brakes

| Part | Check |
|---|---|
| Pads | weekly |

```python
print("<hi>")
```
MD
base64 -d >"$dir/docs/dot.png" <<<iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==

labels() { api GET "$v2/pages/$1/labels" | jq -r '[.results[].name] | sort | join(" ")'; }

adds() {
	md2conf "$dir/docs"
	handbook=$(page Handbook) brakes=$(page Brakes)
	has "$handbook" '.parentId == $home and .version.number == 2 and .version.minorEdit' --arg home "$home"
	has "$handbook" '.body.storage.value | contains("<strong>world</strong>") and contains("ri:filename=\"dot.png\"")'
	has "$handbook" '.body.storage.value | contains("/spaces/\($key)/pages/\($id)/Brakes")' --arg key "$key" --arg id "$(jq -r .id <<<"$brakes")"
	has "$brakes" '.parentId == $id' --arg id "$(jq -r .id <<<"$handbook")"
	has "$brakes" '.body.storage.value | contains("weekly") and contains("print(\"<hi>\")")'
	same "$(labels "$(jq -r .id <<<"$brakes")")" "how-to safety"
	files=$(api GET "$v2/pages/$(jq -r .id <<<"$handbook")/attachments")
	has "$files" '[.results[] | .title, .mediaType] == ["dot.png", "image/png"]'
	curl -fsSL -u "$COMPAT_EMAIL:$token" "$SOPHIDORA_URL/wiki/rest/api/content/$(jq -r .id <<<"$handbook")/child/attachment/$(jq -r '.results[0].id' <<<"$files")/download" | cmp - "$dir/docs/dot.png"
}
check 'publish a folder: pages, tree, links, picture, labels' adds

leaves() {
	md2conf "$dir/docs"
	has "$(page Handbook)" '.version.number == 2'
	has "$(page Brakes)" '.version.number == 2'
}
check 'publish again: nothing changed, no new versions' leaves

changes() {
	sed -i 's/weekly/daily/; s/, "safety"//' "$dir/docs/brakes.md"
	printf more | cat "$dir/docs/dot.png" - >"$dir/dot" && mv "$dir/dot" "$dir/docs/dot.png"
	md2conf "$dir/docs"
	brakes=$(page Brakes)
	has "$brakes" '.version.number == 3 and (.body.storage.value | contains("daily"))'
	same "$(labels "$(jq -r .id <<<"$brakes")")" how-to
	has "$(api GET "$v2/pages/$(jq -r .id <<<"$(page Handbook)")/attachments")" '[.results[].version.number] == [2]'
}
check 'publish changes: text, labels, picture' changes

moved() {
	handbook=$(page Handbook)
	api PUT "$v2/pages/$(jq -r .id <<<"$handbook")" "$(jq '{id, status, title, body: {representation: "storage", value: "<p>By hand</p>"}, version: {number: (.version.number + 1)}}' <<<"$handbook")" >/dev/null
	md2conf "$dir/docs"
	has "$(page Handbook)" '.body.storage.value | contains("By hand") | not'
}
check 'publish over a change by hand' moved

one() {
	printf '# Tyres\n\nPump them up.\n' >"$dir/tyres.md"
	md2conf "$dir/tyres.md" -r "$(jq -r .id <<<"$(page Brakes)")"
	has "$(page Tyres)" '.parentId == $id' --arg id "$(jq -r .id <<<"$(page Brakes)")"
}
check 'publish one file below a page' one

exit $failed
