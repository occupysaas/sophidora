#!/usr/bin/env bash
# Runs the unmodified mark against a running Sophidora. See lib.sh for the
# settings. Needs bash, curl, jq and Linux on x86-64.
cd "$(dirname "$0")"
. ./lib.sh

version=17.5.0
checksum=e7fab249dd2fdb2eb6273b9f009234bb215d93707b17a4ab85ae3cb26ca65c99
curl -fsSL --retry 3 -o "$dir/mark.tar.gz" \
	"https://github.com/kovetskiy/mark/releases/download/v$version/mark_Linux_x86_64.tar.gz"
echo "$checksum  $dir/mark.tar.gz" | sha256sum --check --quiet
mkdir "$dir/bin"
tar -xzf "$dir/mark.tar.gz" -C "$dir/bin" mark

mark() {
	alone MARK_PASSWORD="$token" "$dir/bin/mark" -b "$SOPHIDORA_URL/wiki" -u "$COMPAT_EMAIL" --color never "$@"
}

begin mark
cat >"$dir/docs/wheels.md" <<MD
<!-- Space: $key -->
<!-- Title: Wheels -->
<!-- Label: how-to -->

Then check the **tyre**.
MD

# It asks for spaces and pages through version 1 of the API, which has a
# successor and which we don't offer: decision 83.
account() {
	mark doctor >"$dir/doctor"
	grep -q "logged in as .*$COMPAT_EMAIL" "$dir/doctor"
	grep -q 'platform: Confluence Cloud' "$dir/doctor"
}
check 'log in, and take the server for Confluence Cloud' account

space() { mark doctor "$key"; }
missing 'look at a space' 'not found' space

publish() {
	mark publish -f "$dir/docs/wheels.md"
	page Wheels
}
missing 'publish a page' '404 (Not Found)' publish

compile() { mark publish --compile-only -f "$dir/docs/wheels.md" | grep -qF '<strong>tyre</strong>'; }
check 'show the storage format of a file' compile

exit $failed
