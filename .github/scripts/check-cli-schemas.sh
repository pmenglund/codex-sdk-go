#!/usr/bin/env bash
set -euo pipefail

# The caller installs a checksum-verified binary before exposing it on PATH.
expected="$(<.github/codex/version)"
if [[ "$(codex --version)" != "codex-cli $expected" ]]; then
  echo "Expected codex-cli $expected on PATH" >&2
  exit 1
fi
schema="$(mktemp -d)"
trap 'rm -rf "$schema"' EXIT
codex app-server generate-json-schema --out "$schema"
actual="$(go run ./internal/codegen -schema-digest "$schema")"
if [[ "$actual" != "$(<.github/codex/schema.sha256)" ]]; then
  echo "Official CLI schemas differ from the verified source tree ($actual)" >&2
  exit 1
fi
CODEX_SCHEMA_TEST_DIR="$schema" go test -count=1 -v -run '^TestExternal' ./internal/codegen
go test -count=1 -v -tags=e2e -run '^TestRealCodex(SynchronousCancellationInterrupts|ThreadArchiveRoundTripWithMockProvider|RunSummaryWithMockProvider)$' ./test/e2e
