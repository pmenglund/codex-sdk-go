#!/usr/bin/env bash
set -euo pipefail

# Inspect the complete push range, including mixed version and code changes.
before="$(git rev-parse --verify "$1^{commit}")"
after="$(git rev-parse --verify "$2^{commit}")"
release=false
smoke=false
version="$(git diff --name-only "$before" "$after" -- .github/sdk-version)"
if [[ -n "$version" ]]; then
  release=true
else
  files="$(git diff --name-only "$before" "$after" -- '*.go' go.mod go.sum .github/codex .github/scripts/check-cli-schemas.sh .github/scripts/install-codex-cli.sh .github/workflows/runtime-smoke.yml)"
  if [[ -n "$files" ]]; then smoke=true; fi
fi
printf 'release=%s\nsmoke=%s\n' "$release" "$smoke"
