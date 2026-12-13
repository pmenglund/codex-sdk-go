#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<'USAGE'
Usage: update_codex_protocol.sh check|prepare|verify [--allow-dirty] [--expect COMMIT]

check    Discover the highest stable upstream tag without changing either checkout.
prepare  Preview compatibility, then generate reviewed bindings and version metadata.
verify   Reproduce the prepared files twice, compare the official CLI and run Quality.

--expect pins this operation to the commit reported by check.
--allow-dirty permits reviewed release edits. No operation stages, commits or pushes.
USAGE
}

case "${1:-}" in
  check|prepare|verify) operation="$1"; shift ;;
  -h|--help) usage; exit 0 ;;
  *) usage >&2; exit 2 ;;
esac
expected=""
allow_dirty=0
while (($#)); do
  case "$1" in
    --expect) expected="${2:?--expect needs a commit}"; shift ;;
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

for tool in git go jq gh; do
  if ! command -v "$tool" >/dev/null 2>&1; then
    echo "error: required tool is not installed: $tool" >&2
    exit 1
  fi
done

if [[ ! -f "gen.go" || ! -d "internal/codegen" ]]; then
  echo "error: run this script from the codex-sdk-go repository" >&2
  exit 1
fi

if [[ "$operation" != check && "$allow_dirty" -eq 0 && -n "$(git status --porcelain)" ]]; then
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
upstream_url=https://github.com/openai/codex.git
export GOTOOLCHAIN="go$(awk '/^go / {print $2}' go.mod)"
generated_version="$(sed -n 's/^const GeneratedCodexVersion = "\([0-9.]*\)"/\1/p' protocol/metadata_gen.go)"
generated_commit="$(sed -n 's/^const GeneratedCodexCommit = "\([0-9a-f]*\)"/\1/p' protocol/metadata_gen.go)"
latest="$(git tag --merged HEAD --format='%(if:equals=tag)%(objecttype)%(then)%(refname:short)%(end)' --list 'v*' |
  awk '/^v[0-9]+\.[0-9]+\.[0-9]+$/' | LC_ALL=C sort -V | tail -1)"

check_target() {
  echo "Upstream $selected_tag at $selected_commit, generated $generated_version at $generated_commit, latest SDK ${latest:-unknown}"
  if [[ -n "$expected" && "$selected_commit" != "$expected" ]]; then
    echo "Upstream changed since check. Review the new target before continuing." >&2
    exit 1
  fi
  if [[ -z "$latest" || "$(git rev-parse --is-shallow-repository)" == true ]]; then
    echo "Full SDK history and annotated tags required. Fetch origin and its tags." >&2
    exit 1
  fi
  if [[ "$(printf '%s\n%s\n' "$selected_tag" "rust-v$generated_version" | LC_ALL=C sort -V | tail -1)" != "$selected_tag" ]]; then
    echo "Upstream is older than the generated protocol. Refusing a downgrade." >&2
    exit 1
  fi
  if [[ "$selected_tag" == "rust-v$generated_version" && "$generated_commit" != "$selected_commit" ]]; then
    echo "Published upstream tag no longer matches generated commit" >&2
    exit 1
  fi
}

if [[ "$operation" == check ]]; then
  discover_upstream_codex_source "$upstream_url"
  check_target
  if [[ "$selected_commit" == "$generated_commit" && "$selected_tag" == "rust-v$generated_version" ]]; then
    echo "Protocol is current."
  else
    echo "Protocol update available."
  fi
  exit 0
fi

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
select_upstream_codex_source "$codex_root" "$upstream_url" "$temporary_ref"
check_target
echo "Selected upstream Codex tag: $selected_tag"
git -C "$codex_root" worktree add --detach "$generation_root" "$selected_commit"
if [[ "$(git -C "$generation_root" rev-parse HEAD)" != "$selected_commit" || ! -d "$generation_root/codex-rs" ]]; then
  echo "error: verified Codex source checkout is invalid for $selected_tag at $selected_commit" >&2
  exit 1
fi
echo "Verified upstream Codex commit: $selected_commit"

version="${selected_tag#rust-v}"
schemas=codex-rs/app-server-protocol/schema/json
schema_dir="$generation_root/$schemas"
go run ./internal/codegen -schema-digest "$schema_dir" > "$generation_tmp/schema.sha256"
gh api "repos/openai/codex/releases/tags/$selected_tag" | release_checksums "$selected_tag" > "$generation_tmp/checksums.txt"
sdk_tag="$(.github/scripts/sdk-release-tag.sh)"

if [[ "$operation" == prepare ]]; then
  if [[ "$sdk_tag" == "$latest" && "$selected_commit" == "$generated_commit" ]] && git diff --quiet "$latest" -- protocol/metadata_gen.go; then
    echo "Protocol is current. No release files changed."
    exit 0
  fi
  sdk_version="$(next_sdk_version "$latest" "$version" "${sdk_tag#v}")"
  .github/scripts/validate-release-tag.sh "v$sdk_version"

  base="$generation_tmp/base"
  mkdir -p "$base/schemas"
  git archive "$latest" -- ':(top,glob)*.go' protocol rpc | tar -xf - -C "$base"
  old_commit="$(sed -n 's/^const GeneratedCodexCommit = "\([0-9a-f]*\)"/\1/p' "$base/protocol/metadata_gen.go")"
  [[ "$old_commit" =~ ^[0-9a-f]{40}$ ]] || { echo "Missing published source SHA" >&2; exit 1; }
  if ! git -C "$codex_root" cat-file -e "$old_commit^{commit}" 2>/dev/null; then
    git -C "$codex_root" fetch --no-tags "$upstream_url" "$old_commit"
  fi
  git -C "$codex_root" archive "$old_commit:$schemas" | tar -xf - -C "$base/schemas"
  echo "Schema files changed since $latest"
  git -C "$codex_root" diff --name-status "$old_commit" "$selected_commit" -- "$schemas"
  for envelope in ClientRequest ServerRequest ClientNotification ServerNotification; do
    jq -r '.oneOf[].properties.method.enum[]' "$base/schemas/$envelope.json" | LC_ALL=C sort > "$generation_tmp/old-methods"
    jq -r '.oneOf[].properties.method.enum[]' "$schema_dir/$envelope.json" | LC_ALL=C sort > "$generation_tmp/new-methods"
    echo "$envelope methods"
    diff -u "$generation_tmp/old-methods" "$generation_tmp/new-methods" || [[ "$?" == 1 ]]
  done
  env -u CODEX_REPO_REF CODEX_REPO_ROOT="$generation_root" go run ./internal/codegen -review "$base"
  run_verified_generation "$generation_root"
  grep -Fxq "const GeneratedCodexVersion = \"$version\"" protocol/metadata_gen.go || { echo "Source version differs from tag" >&2; exit 1; }
  cp "$generation_tmp/checksums.txt" "$generation_tmp/schema.sha256" .github/codex/
  printf '%s\n' "$version" > .github/codex/version
  printf '%s\n' "$sdk_version" > .github/sdk-version
  registry=internal/migrations/registry.json
  assign_pending_migrations "$latest" "v$sdk_version" "$registry" "$generation_tmp/registry.json"
  cp "$generation_tmp/registry.json" "$registry"
  go run ./internal/migrations -write
  git diff --stat "$latest" -- protocol rpc
  git status --short
  echo "Review generated changes and update migration notes before verify."
  exit 0
fi

if [[ "$generated_version" != "$version" || "$generated_commit" != "$selected_commit" || "$(<.github/codex/version)" != "$version" ]]; then
  echo "Prepared source, CLI or version differs from upstream. Rerun prepare." >&2
  exit 1
fi
if [[ "$sdk_tag" != "$latest" ]]; then
  .github/scripts/validate-release-tag.sh "$sdk_tag"
elif ! git diff --quiet "$latest" -- protocol/metadata_gen.go; then
  echo "New protocol requires a new SDK version" >&2
  exit 1
fi
diff -u .github/codex/checksums.txt "$generation_tmp/checksums.txt"
diff -u .github/codex/schema.sha256 "$generation_tmp/schema.sha256"
export CODEX_SCHEMA_TEST_DIR="$schema_dir"
go test -count=2 -run '^TestExternal' ./internal/codegen
.github/scripts/install-codex-cli.sh --destination "$generation_tmp/bin"
PATH="$generation_tmp/bin:$PATH" .github/scripts/check-cli-schemas.sh
.github/scripts/verify-protocol-quality.sh
echo "Both generations, official CLI comparison and all quality gates passed."
git status --short
