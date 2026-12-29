#!/usr/bin/env bash
# Usage: scripts/smoke-compose.sh
# Builds the image and tries compose.yaml as README.md describes it, with its
# own project name and port, then deletes all of it. Never prints a password.
set -euo pipefail
cd "$(dirname "$0")/.."

export COMPOSE_PROJECT_NAME=sophidora-smoke SOPHIDORA_VERSION=smoke SOPHIDORA_PORT=${SOPHIDORA_PORT:-18490}
site=http://127.0.0.1:$SOPHIDORA_PORT
work=$(mktemp -d)
finish() {
	status=$?
	[ "$status" = 0 ] || docker compose logs --tail 50 sophidora db || true
	docker compose down --volumes || status=1
	docker image rm ghcr.io/occupysaas/sophidora:smoke || status=1
	rm -rf "$work"
	exit "$status"
}
trap finish EXIT

# sign_in <password> prints the HTTP status.
sign_in() {
	printf '{"email":"ada@example.com","password":"%s"}' "$1" |
		curl -sS -o "$work/answer" -c "$work/cookies" -w '%{http_code}' \
			-H 'Content-Type: application/json' --data @- "$site/api/sophidora/1/session"
}
docker compose up -d --build
curl -sS --fail --retry 60 --retry-delay 2 --retry-all-errors "$site/healthz"
echo

echo "Add an account and sign in"
password=$(head -c 16 /dev/urandom | sha256sum | cut -c 1-32)
printf '%s\n' "$password" |
	docker compose run --rm -T sophidora add-user -email ada@example.com -name "Ada Bello" -admin
[ "$(sign_in "$password")" = 200 ]
[ "$(sign_in wrong)" = 401 ]
curl -sS --fail "$site/" | grep -q '<div id="app"'

echo "Stopping keeps the data"
docker compose down
docker compose up -d
curl -sS --fail --retry 60 --retry-delay 2 --retry-all-errors "$site/healthz"
[ "$(sign_in "$password")" = 200 ]

echo "The image has its licences"
docker compose cp sophidora:/licenses "$work/"
for file in LICENSE NOTICE THIRD-PARTY-LICENSES.txt; do [ -s "$work/licenses/$file" ]; done
echo "All good"
