#!/usr/bin/env bash
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
scratch="$(mktemp -d)"
trap 'rm -rf "$scratch"' EXIT
cat > "$scratch/codex" <<'FAKE'
#!/usr/bin/env bash
set -euo pipefail
if [[ "$1" == --version ]]; then
  echo "codex-cli ${VERSION:-$(<.github/codex/version)}"
else
  [[ "$1 $2 $3" == "app-server generate-json-schema --out" ]]
  echo '{}' > "$4/result.json"
fi
FAKE
cat > "$scratch/go" <<'FAKE'
#!/usr/bin/env bash
set -euo pipefail
if [[ "$1" == run ]]; then
  [[ "$3" == -schema-digest && -s "$4/result.json" ]]
  echo "${DIGEST:-$(<.github/codex/schema.sha256)}"
else
  if [[ "$*" == *internal/codegen* ]]; then
    [[ -s "$CODEX_SCHEMA_TEST_DIR/result.json" ]]
  fi
  echo "$*" >> "$LOG"
fi
FAKE
chmod +x "$scratch/codex" "$scratch/go"
export PATH="$scratch:$PATH" LOG="$scratch/log"
for drift in VERSION=0.0.0 DIGEST=incorrect; do
  if env "$drift" .github/scripts/check-cli-schemas.sh >/dev/null 2>&1 || [[ -e "$LOG" ]]; then
    echo "CLI smoke accepted $drift" >&2
    exit 1
  fi
done
.github/scripts/check-cli-schemas.sh
grep -q 'internal/codegen' "$LOG"
grep -q 'test/e2e' "$LOG"
