#!/usr/bin/env bash
# Usage: scripts/smoke-upgrade.sh <release or commit>
# Starts a published release, or builds an older commit, with its own compose.yaml.
# Fills it, upgrades it to this copy of the repository, and checks that everyone still
# gets the same answers. Then it restores the backup from before the upgrade into an
# empty database, as README.md describes it, and checks again. New fields in an answer
# are fine. Needs Docker, curl and jq. It has its own project name and port, and
# deletes all of it at the end. Never prints a password.
set -euo pipefail
cd "$(dirname "$0")/.."

from=${1:?usage: smoke-upgrade.sh <release or commit>}
export COMPOSE_PROJECT_NAME=sophidora-upgrade SOPHIDORA_PORT=${SOPHIDORA_PORT:-18491}
site=http://127.0.0.1:$SOPHIDORA_PORT
own=/api/sophidora/1 v2=/wiki/api/v2
image=ghcr.io/occupysaas/sophidora
work=$(mktemp -d)
mkdir "$work/old"
compose=(docker compose -f "$work/old/compose.yaml")
finish() {
	status=$?
	[ "$status" = 0 ] || "${compose[@]}" logs --tail 50 sophidora db || true
	"${compose[@]}" down --volumes || status=1
	docker image rm "$image:upgrade-from" "$image:upgrade-to" >/dev/null 2>&1 || true
	rm -rf "$work"
	exit "$status"
}
trap finish EXIT

healthy() { curl -sS --fail --retry 150 --retry-delay 1 --retry-all-errors "$site/healthz" >/dev/null 2>&1; }
sql() { "${compose[@]}" exec -T db psql -U sophidora -qAt -v ON_ERROR_STOP=1 "$@"; }
# api <person> <method> <path> [body] sends a request as someone who signed in.
api() {
	printf '%s' "${4-}" | curl -sS --fail-with-body --max-time 60 -b "$work/$1.cookies" -c "$work/$1.cookies" \
		-X "$2" -H 'Content-Type: application/json' --data-binary @- "$site$3"
}
# add_page <title> <text in storage format> [page above] prints the id.
add_page() {
	api mei POST $v2/pages "$(jq -n --arg space "$space" --arg title "$1" --arg value "$2" --arg above "${3-}" \
		'{spaceId: $space, title: $title, body: {representation: "storage", $value}} + if $above == "" then {} else {parentId: $above} end')" | jq -r .id
}
# indexed waits until the search knows all pages.
indexed() {
	for _ in $(seq 60); do
		[ "$(api mei GET "$own/search?query=upgradable" | jq '.results | length')" != 3 ] || return 0
		sleep 1
	done
	echo "The search doesn't find the pages"
	return 1
}

people=(ada mei kim)
# snapshot <folder> keeps what each person gets for the same requests.
snapshot() {
	local who path n
	for who in "${people[@]}"; do
		mkdir -p "$1/$who"
		n=0
		while read -r path; do
			n=$((n + 1))
			printf 'url = "%s"\noutput = "%s"\n' "$site$path" "$1/$who/$n.json"
		done <"$work/paths" >"$work/requests"
		curl -sS --globoff -b "$work/$who.cookies" -K "$work/requests"
	done
}
# compare <before> <after> fails if anything is gone or different, and prints it.
compare() {
	local who path n
	for who in "${people[@]}"; do
		n=0
		while read -r path; do
			n=$((n + 1))
			jq -nr --arg where "$who $path" --slurpfile before "$1/$who/$n.json" --slurpfile after "$2/$who/$n.json" '
				def changes($b): . as $a |
					if type == "object" and ($b | type) == "object" then
						keys[] as $k | ".\($k)" + if $b | has($k) then $a[$k] | changes($b[$k]) else " is gone" end
					elif type == "array" and ($b | type) == "array" and length == ($b | length) then
						range(length) as $i | "[\($i)]" + ($a[$i] | changes($b[$i]))
					elif $a == $b then empty
					else ": \($a | tojson | .[:300]) became \($b | tojson | .[:300])" end;
				$before[0] | changes($after[0]) | "\($where) \(.)"'
		done <"$work/paths"
	done >"$work/changes"
	if [ -s "$work/changes" ]; then
		echo "$(wc -l <"$work/changes") answers differ, of which some are:"
		head -100 "$work/changes"
		return 1
	fi
}

echo "Start Sophidora $from"
if [[ $from =~ ^[0-9]+\.[0-9]+\.[0-9]+(-.+)?$ ]]; then
	# CI has only the newest commits.
	git rev-parse -q --verify "v$from^{commit}" >/dev/null || git fetch -q --depth 1 origin tag "v$from"
	git show "v$from:compose.yaml" >"$work/old/compose.yaml"
	export SOPHIDORA_VERSION=$from
else
	git archive "$from" | tar -x -C "$work/old"
	export SOPHIDORA_VERSION=upgrade-from
	"${compose[@]}" build --quiet sophidora
fi
"${compose[@]}" up -d --quiet-pull --no-build
healthy
password=$(openssl rand -hex 16)
add_user() { "${compose[@]}" run --rm -T sophidora add-user -email "$1@example.com" -name "$2" "${@:3}" <<<"$password" >/dev/null; }
sign_in() { api "$1" POST $own/session "$(jq -n --arg email "$1@example.com" --arg password "$password" '{$email, $password}')" | jq -r .user.id; }
add_user ada "Ada Bello" -admin
add_user mei "Mei Tanaka"
add_user kim "Kim Lind"
ada=$(sign_in ada) mei=$(sign_in mei) kim=$(sign_in kim)
[ "${#ada}" = 32 ] && [ "${#mei}" = 32 ]

echo "Fill it"
token=$(api mei POST $own/tokens '{"name":"Script"}' | jq -r .token)
space=$(api mei POST $v2/spaces '{"key":"BIKE","name":"Workshop"}' | jq -r .id)
hidden=$(api mei POST $v2/spaces '{"key":"HIDDEN","name":"Hidden"}' | jq -r .id)
api mei PUT "$own/spaces/$hidden/permissions" '{"kind":"everyone","allows":[]}' >/dev/null
group=$(api ada POST $own/groups '{"name":"Mechanics"}' | jq -r .id)
api ada PUT "$own/groups/$group/members/$kim" >/dev/null
api mei PUT "$own/spaces/$hidden/permissions" "$(jq -n --arg id "$group" '{kind: "group", $id, allows: ["view"]}')" >/dev/null
brakes=$(add_page Brakes '<p>An upgradable page about pads.</p><ac:structured-macro ac:name="info"><ac:rich-text-body><p>Check them often.</p></ac:rich-text-body></ac:structured-macro><ac:structured-macro ac:name="unknown"><ac:parameter ac:name="a">b</ac:parameter></ac:structured-macro>')
tyres=$(add_page Tyres '<p>Upgradable too. See <ac:link><ri:page ri:content-title="Brakes" /></ac:link>.</p><table><tbody><tr><th>Size</th><td>28</td></tr></tbody></table>' "$brakes")
secret=$(add_page Prices '<p>Upgradable, but only for some.</p>' "$brakes")
trashed=$(add_page Old '<p>Old.</p>')
api mei PUT "$v2/pages/$brakes" "$(jq -n --arg id "$brakes" '{$id, status: "current", title: "Brakes and pads", body: {representation: "storage", value: "<p>An upgradable page about new pads.</p><p>Second part.</p>"}, version: {number: 2, message: "Newer"}}')" >/dev/null
api mei PUT "$own/pages/$secret/restrictions" '{"restriction":"view","entries":[]}' >/dev/null
api mei DELETE "$v2/pages/$trashed"
api mei PUT "$own/pages/$tyres/draft" "$(api mei GET "$own/pages/$tyres/document" | jq '{basedOn: .version.number, title: "Tyres, a draft", document}')" >/dev/null
printf 'Pads: 12\n' >"$work/pads.txt"
file=$(curl -sS --fail-with-body -b "$work/mei.cookies" -F "file=@$work/pads.txt;type=text/plain" "$site$own/pages/$brakes/attachments" | jq -r '.id // .results[0].id')
comment=$(api kim POST $v2/footer-comments "$(jq -n --arg page "$brakes" '{pageId: $page, body: {representation: "storage", value: "<p>Good to know.</p>"}}')" | jq -r .id)
api mei POST $v2/footer-comments "$(jq -n --arg id "$comment" '{parentCommentId: $id, body: {representation: "storage", value: "<p>Thanks.</p>"}}')" >/dev/null
api kim POST $v2/inline-comments "$(jq -n --arg page "$brakes" '{pageId: $page, body: {representation: "storage", value: "<p>Which ones?</p>"}, inlineCommentProperties: {textSelection: "new pads", textSelectionMatchCount: 1, textSelectionMatchIndex: 0}}')" >/dev/null
api mei POST "$own/pages/$brakes/labels" '{"add":["safety"]}' >/dev/null
api kim PUT "$own/spaces/$space/watch" '{"watching":true}' >/dev/null
indexed

{
	printf '%s\n' $own/session $own/tokens $own/groups "$own/groups/$group/members" $own/notifications $own/notifications/count \
		$own/notification-settings $own/people $own/spaces $own/pages $own/labels "$own/search?query=upgradable" "$own/search?query=pads" \
		$v2/spaces "$v2/pages?body-format=storage" "$v2/attachments/$file" "$own/attachments/$file/versions" "$v2/footer-comments/$comment/children"
	for id in "$space" "$hidden"; do
		printf '%s\n' "$v2/spaces/$id" "$v2/spaces/$id/pages" "$own/spaces/$id/"{tree,rights,permissions,watch,removed}
	done
	for id in "$brakes" "$tyres" "$secret" "$trashed"; do
		printf '%s\n' "$v2/pages/$id?body-format=storage" "$v2/pages/$id/"{direct-children,ancestors,versions,attachments,footer-comments,inline-comments} \
			"$own/pages/$id/"{document,restrictions,draft,comments,links-here,watch} "$own/pages/$id/versions/1/document"
	done
} >"$work/paths"
snapshot "$work/before"
echo "Kept $(($(wc -l <"$work/paths") * ${#people[@]})) answers"
# Otherwise broken requests would look the same before and after.
broken=$(cat "$work"/before/mei/*.json | jq -s '[.[] | select(type == "object" and has("errors"))] | length')
[ "$(api kim GET "$own/search?query=upgradable" | jq '.results | length')" = 2 ]
[ "$broken" -le 4 ] || { echo "$broken requests of the space's owner fail"; exit 1; }

echo "Upgrade to this version"
"${compose[@]}" exec -T db pg_dump -U sophidora -Fc sophidora >"$work/sophidora.dump"
"${compose[@]}" stop sophidora
export SOPHIDORA_VERSION=upgrade-to
compose=(docker compose)
"${compose[@]}" build --quiet sophidora
"${compose[@]}" up -d --no-build
healthy
indexed
snapshot "$work/after"
compare "$work/before" "$work/after"
echo "Everyone gets the same answers, with the sessions from before"

works() {
	curl -sS --fail -u "mei@example.com:$token" "$site$v2/pages/$brakes" | jq -e '.title == "Brakes and pads"' >/dev/null
	curl -sS --fail -b "$work/kim.cookies" "$site$own/attachments/$file/download" | cmp - "$work/pads.txt"
	# Signing in replaces the session, which the backup doesn't have.
	cp "$work/kim.cookies" "$work/kept"
	sign_in kim >/dev/null
	mv "$work/kept" "$work/kim.cookies"
	add_page "After $1" '<p>New.</p>' >/dev/null
}
echo "Tokens, files and new pages work"
works "the upgrade"

echo "Restore the backup into an empty database"
"${compose[@]}" down --volumes
"${compose[@]}" up -d --wait db
"${compose[@]}" exec -T db pg_restore -U sophidora -d sophidora --exit-on-error <"$work/sophidora.dump"
"${compose[@]}" up -d --no-build
healthy
indexed
snapshot "$work/restored"
compare "$work/before" "$work/restored"
works "the restore"
echo "All good"
