#!/usr/bin/env bash
set -euo pipefail
tag="$(.github/scripts/sdk-release-tag.sh)"
[[ "$1" == "$tag" ]] || { echo "SDK tag mismatch" >&2; exit 1; }
commit="$(git rev-parse HEAD)"
codex="$(<.github/codex/version)"
source_sha="$(sed -n 's/^const GeneratedCodexCommit = "\([0-9a-f]*\)"/\1/p' protocol/metadata_gen.go)"
digest="$(<.github/codex/schema.sha256)"
[[ "$source_sha" =~ ^[a-f0-9]{40}$ && "$digest" =~ ^[a-f0-9]{64}$ && "$GITHUB_RUN_ID" =~ ^[0-9]+$ ]] || exit 1
repo="$GITHUB_SERVER_URL/$GITHUB_REPOSITORY"
if [[ "${2:-}" == --verify ]]; then
  annotation="$(cat)"
  # An idempotent retry can run in a different workflow invocation.
  run="${annotation##* }"
  [[ "$run" =~ /actions/runs/[0-9]+$ ]] || { echo "Missing publication run in annotated tag" >&2; exit 1; }
  expected="$(GITHUB_RUN_ID="${run##*/}" "$0" "$tag")"
  [[ "$annotation" == "$expected" ]] || { echo "Conflicting publication evidence in $tag" >&2; exit 1; }
  exit 0
fi
cat <<RECORD
Release $tag

- SDK commit $repo/commit/$commit
- Codex $codex at https://github.com/openai/codex/commit/$source_sha
- Stable schema SHA-256 $digest
- Quality, production CLI checks and trusted E2E passed
- Publication run $repo/actions/runs/$GITHUB_RUN_ID
RECORD
