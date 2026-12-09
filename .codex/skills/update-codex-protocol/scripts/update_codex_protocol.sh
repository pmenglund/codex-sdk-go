#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<'USAGE'
Usage: update_codex_protocol.sh [--allow-dirty]

Fetch upstream openai/codex tags, choose the highest stable rust-vMAJOR.MINOR.PATCH
tag, generate twice to prove determinism, and run the complete local quality gate.
The script prepares changes for the skill's reviewed pull-request handoff; it never
commits, tags, stages, or pushes changes itself.
Staticcheck v0.8.1 and govulncheck v1.3.0 are run through Go's pinned module
tool support, so no separately installed analyzer binary is required.

Options:
  --allow-dirty  Run while preserving intentional pre-existing changes.
  -h, --help     Show this help.
USAGE
}

allow_dirty=0
while (($#)); do
  case "$1" in
    --allow-dirty) allow_dirty=1 ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "unknown argument: $1" >&2
      usage >&2
      exit 2
      ;;
  esac
  shift
done

sdk_root="$(git rev-parse --show-toplevel)"
cd "$sdk_root"

for tool in git go cargo; do
  if ! command -v "$tool" >/dev/null 2>&1; then
    echo "error: required tool is not installed: $tool" >&2
    exit 1
  fi
done

if [[ ! -f "gen.go" || ! -d "internal/codegen" ]]; then
  echo "error: run this script from the codex-sdk-go repository" >&2
  exit 1
fi

if [[ "$allow_dirty" -eq 0 && -n "$(git status --porcelain)" ]]; then
  echo "error: SDK worktree has pre-existing changes; rerun with --allow-dirty only after reviewing them" >&2
  git status --short
  exit 1
fi

strip_quotes() {
  local value="$1"
  value="${value#"${value%%[![:space:]]*}"}"
  value="${value%"${value##*[![:space:]]}"}"
  if [[ "$value" == \"*\" && "$value" == *\" ]]; then
    value="${value:1:${#value}-2}"
  elif [[ "$value" == \'*\' && "$value" == *\' ]]; then
    value="${value:1:${#value}-2}"
  fi
  printf '%s\n' "$value"
}

expand_home() {
  local value="$1"
  value="${value//\$\{HOME\}/$HOME}"
  value="${value//\$HOME/$HOME}"
  if [[ "$value" == "~/"* ]]; then
    value="$HOME/${value#~/}"
  fi
  printf '%s\n' "$value"
}

codex_root="${CODEX_REPO_ROOT:-}"
if [[ -z "$codex_root" && -f ".envrc" ]]; then
  envrc_line="$(grep -E '^[[:space:]]*(export[[:space:]]+)?CODEX_REPO_ROOT=' .envrc | tail -n 1 || true)"
  if [[ -n "$envrc_line" ]]; then
    envrc_value="${envrc_line#*=}"
    codex_root="$(expand_home "$(strip_quotes "$envrc_value")")"
  fi
fi
if [[ -z "$codex_root" && -d "../codex/.git" ]]; then
  codex_root="../codex"
fi
if [[ -z "$codex_root" ]]; then
  echo "error: CODEX_REPO_ROOT is not set, not present in .envrc, and ../codex was not found" >&2
  exit 1
fi
if ! git -C "$codex_root" rev-parse --show-toplevel >/dev/null 2>&1; then
  echo "error: CODEX_REPO_ROOT does not point to a git repository: $codex_root" >&2
  exit 1
fi
codex_root="$(cd "$codex_root" && pwd)"

source "$sdk_root/.github/scripts/codex-updater-source.sh"

generation_tmp="$(mktemp -d "${TMPDIR:-/tmp}/codex-sdk-go-upstream.XXXXXX")"
generation_root="$generation_tmp/codex-source"
temporary_ref="refs/codex-sdk-go/updater/$(basename "$generation_tmp")"
cleanup_generation() {
  git -C "$codex_root" worktree remove --force "$generation_root" >/dev/null 2>&1 || true
  git -C "$codex_root" update-ref -d "$temporary_ref" >/dev/null 2>&1 || true
  rm -rf "$generation_tmp"
}
trap cleanup_generation EXIT

echo "Fetching upstream Codex tags in $codex_root"
select_upstream_codex_source "$codex_root" "https://github.com/openai/codex.git" "$temporary_ref"
echo "Selected upstream Codex tag: $selected_tag"
git -C "$codex_root" worktree add --detach "$generation_root" "$selected_commit"
if [[ "$(git -C "$generation_root" rev-parse HEAD)" != "$selected_commit" || ! -d "$generation_root/codex-rs" ]]; then
  echo "error: verified Codex source checkout is invalid for $selected_tag at $selected_commit" >&2
  exit 1
fi
echo "Verified upstream Codex commit: $selected_commit"

echo "Running first deterministic generation"
run_verified_generation "$generation_root"
first_manifest="$(.github/scripts/content-manifest.sh protocol rpc internal/codegen)"
echo "Running second deterministic generation"
run_verified_generation "$generation_root"
second_manifest="$(.github/scripts/content-manifest.sh protocol rpc internal/codegen)"
if [[ "$first_manifest" != "$second_manifest" ]]; then
  echo "error: a second generation changed generated output" >&2
  exit 1
fi

unformatted="$(gofmt -l $(git ls-files '*.go'))"
if [[ -n "$unformatted" ]]; then
  echo "$unformatted"
  exit 1
fi
.github/scripts/validate-codex-metadata.sh
.github/scripts/test-validate-codex-metadata.sh
.github/scripts/test-install-codex-cli.sh
.github/scripts/test-update-codex-protocol-source.sh
# Validate the reviewed manual types and union inventory against this exact source.
schema_dir="$generation_tmp/schema"
(cd "$generation_root/codex-rs" && cargo run -p codex-cli --bin codex -- app-server generate-json-schema --out "$schema_dir")
export CODEX_SCHEMA_TEST_DIR="$schema_dir"
go run ./internal/migrations -check
go vet ./...
go test ./...
go test -race ./...
go run honnef.co/go/tools/cmd/staticcheck@v0.8.1 ./...
go run golang.org/x/vuln/cmd/govulncheck@v1.3.0 ./...
git diff --check

echo "Generation and all quality gates passed. Changes are ready for the skill's reviewed pull-request handoff."
git status --short
