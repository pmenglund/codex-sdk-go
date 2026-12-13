#!/usr/bin/env bash
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
export GITHUB_SERVER_URL=https://github.com GITHUB_REPOSITORY=example/sdk GITHUB_RUN_ID=12345
tag="$(.github/scripts/sdk-release-tag.sh)"
body="$(.github/scripts/release-evidence.sh "$tag")"
for expected in "Release $tag" "$(git rev-parse HEAD)" "$(<.github/codex/schema.sha256)" "https://github.com/example/sdk/actions/runs/12345"; do
  grep -Fq "$expected" <<< "$body"
done
if .github/scripts/release-evidence.sh invalid-tag 2>/dev/null; then
  echo "accepted incorrect tag" >&2
  exit 1
fi
GITHUB_RUN_ID=54321 .github/scripts/release-evidence.sh "$tag" --verify <<< "$body"
for invalid in "Release $tag" "${body/Stable schema SHA-256/Incorrect}" "${body/12345/invalid}"; do
  if .github/scripts/release-evidence.sh "$tag" --verify <<< "$invalid" 2>/dev/null; then
    echo "accepted conflicting publication evidence" >&2
    exit 1
  fi
done
