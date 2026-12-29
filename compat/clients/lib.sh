# Shared by the scripts here, which run unmodified programs for Confluence against
# a running Sophidora, and check what they did through our own requests.
# Adapted from Gidora, https://github.com/occupysaas/gidora, commit
# 8fbdf5e2f5da44d9308af10e8fd3e19bff8441af.
#
# Settings, from the environment:
#   SOPHIDORA_URL     such as http://127.0.0.1:8080
#   COMPAT_EMAIL      an administrator made for this
#   COMPAT_PASSWORD
#
# Each script adds two spaces and an API token. At the end it removes the token and
# archives the spaces, which nobody can delete.
set -euo pipefail
: "${SOPHIDORA_URL:?}" "${COMPAT_EMAIL:?}" "${COMPAT_PASSWORD:?}"

v2=/wiki/api/v2
# Everything lives here, also what the programs take for the home directory.
dir=$(mktemp -d)
mkdir "$dir/home" "$dir/docs"
key=C${EPOCHSECONDS: -8}$((RANDOM % 10))
spaces=()
token_id=
clean_up() {
	local id
	for id in "${spaces[@]}"; do api PUT "/api/sophidora/1/spaces/$id" '{"status":"archived"}' >/dev/null || true; done
	[ -z "$token_id" ] || api DELETE "/api/sophidora/1/tokens/$token_id" >/dev/null || true
	rm -rf "$dir"
}
trap clean_up EXIT

# api METHOD PATH [BODY] sends a request of our own.
api() {
	printf '%s' "${3-}" | curl -sS --fail-with-body --max-time 30 -b "$dir/cookies" -c "$dir/cookies" \
		-X "$1" -H 'Content-Type: application/json' --data-binary @- "$SOPHIDORA_URL$2"
}

# alone runs a program so that nothing from this shell reaches it, such as
# someone's own settings.
alone() {
	env -i PATH="$PATH" HOME="$dir/home" XDG_CONFIG_HOME="$dir/home/.config" TERM=dumb timeout 60 env "$@" </dev/null
}

# has JSON FILTER [ARGS] checks an answer with a jq filter.
has() {
	jq -e "${@:3}" "$2" >/dev/null <<<"$1" || { echo "wrong: $2 in $1"; return 1; }
}

same() { [ "$1" = "$2" ] || { printf 'got:\n%s\nwant:\n%s\n' "$1" "$2"; return 1; }; }

failed=0
# try runs a check in a subshell where any failing command ends it.
try() {
	set +e
	(set -e; "$@") >"$dir/output" 2>&1
	status=$?
	set -e
}
# check NAME FUNCTION
check() {
	try "$2"
	if [ $status = 0 ]; then echo "ok       $1"; return; fi
	echo "FAILED   $1"
	sed 's/^/         /' "$dir/output"
	failed=1
}
# missing NAME MESSAGE FUNCTION is a check that can't pass yet, and gives MESSAGE.
# When that changes, this fails: make it a check, and update docs/compat/clients.md.
missing() {
	try "$3"
	if [ $status != 0 ] && grep -qF -- "$2" "$dir/output"; then echo "missing  $1"; return; fi
	echo "CHANGED  $1: this no longer fails with \"$2\""
	sed 's/^/         /' "$dir/output"
	failed=1
}

# begin NAME signs in and makes a token and two spaces.
begin() {
	local made
	api POST /api/sophidora/1/session "$(jq -n '{email: env.COMPAT_EMAIL, password: env.COMPAT_PASSWORD}')" >/dev/null
	made=$(api POST /api/sophidora/1/tokens "$(jq -n --arg name "$1" '{$name}')")
	token=$(jq -r .token <<<"$made")
	token_id=$(jq -r .id <<<"$made")
	made=$(api POST $v2/spaces "$(jq -n --arg key "$key" '{$key, name: "Compat \($key)"}')")
	space=$(jq -r .id <<<"$made")
	home=$(jq -r .homepageId <<<"$made")
	spaces+=("$space")
	# md2conf only starts on a server with more than one space.
	made=$(api POST $v2/spaces "$(jq -n --arg key "${key}B" '{$key, name: "Compat \($key)"}')")
	spaces+=("$(jq -r .id <<<"$made")")
}

# page TITLE prints the page with its text.
page() {
	api GET "$v2/pages?space-id=$space&body-format=storage&title=$(jq -rn --arg t "$1" '$t|@uri')" | jq -e '.results[0]'
}
