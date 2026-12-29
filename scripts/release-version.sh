#!/usr/bin/env bash
# Usage: scripts/release-version.sh <branch>
# Prints the version that a push of this commit to a release branch releases: its
# tag without the v. Prints nothing if it has no version tag, for a dry run. Fails
# if it may not be released from there.
set -euo pipefail
cd "$(dirname "$0")/.."
branch=${1:?usage: release-version.sh <branch>}
fail() { echo "$1" >&2; exit 1; }

number='(0|[1-9][0-9]*)'
if [[ $branch =~ ^release-($number\.$number)$ ]]; then
	line=${BASH_REMATCH[1]} # patches of an older version, which may leave main
elif [ "$branch" = release ]; then
	line=
	git merge-base --is-ancestor HEAD origin/main || fail "This commit isn't on main"
else
	fail "$branch is no release branch: use release, or one such as release-0.1"
fi

tags=$(git tag --points-at HEAD --list 'v*')
[ -n "$tags" ] || exit 0
[ "$(wc -l <<<"$tags")" = 1 ] || fail "This commit has several version tags: ${tags//$'\n'/, }"
[[ $tags =~ ^v($number\.$number)\.$number(-[0-9A-Za-z]+(\.[0-9A-Za-z]+)*)?$ ]] ||
	fail "The tag $tags must look like v0.1.0 or v0.1.0-rc.1"
[ -z "$line" ] || [ "$line" = "${BASH_REMATCH[1]}" ] || fail "$tags doesn't belong on the branch $branch"
echo "${tags#v}"
