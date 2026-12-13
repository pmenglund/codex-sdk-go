#!/usr/bin/env bash
set -euo pipefail
scripts="$(dirname "$(realpath "$0")")"
repo="$(mktemp -d)"
trap 'rm -rf "$repo"' EXIT
git init -q "$repo"
cd "$repo"
git config user.name test
git config user.email test@example.org
mkdir .github
echo 0.177.3 > .github/sdk-version
git add .github/sdk-version
git commit -qm base
check_route() {
  git add -- "$1"
  git commit -qm "change $1"
  actual="$("$scripts/main-routing.sh" HEAD^ HEAD)"
  [[ "$actual" == "$(printf 'release=%s\nsmoke=%s' "$2" "$3")" ]] || { echo "wrong route for $1: $actual" >&2; exit 1; }
}
echo notes > README.md
check_route README.md false false
echo code > client.go
check_route client.go false true
echo 0.177.4 > .github/sdk-version
git add .github/sdk-version
echo code2 >> client.go
check_route client.go true false
echo 0.178.0 > .github/sdk-version
check_route .github/sdk-version true false
if "$scripts/main-routing.sh" missing HEAD >/dev/null 2>&1; then
  echo "accepted missing base" >&2
  exit 1
fi
