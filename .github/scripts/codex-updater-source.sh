#!/usr/bin/env bash

# Shared with the offline updater fixture. The updater owns the temporary ref
# and worktree cleanup; this file only selects a source and runs generation.
discover_upstream_codex_source() {
  local upstream_url="$1"
  local remote_refs base_commit peeled_commit

  selected_tag=
  selected_commit=
  if ! remote_refs="$(git ls-remote --tags "$upstream_url" 'refs/tags/rust-v*')"; then
    echo "error: cannot list upstream Codex tags at $upstream_url" >&2
    return 1
  fi
  selected_tag="$(printf '%s\n' "$remote_refs" | awk -F '\t' '
    $2 ~ /^refs\/tags\/rust-v[0-9]+\.[0-9]+\.[0-9]+$/ {
      sub(/^refs\/tags\//, "", $2)
      print $2
    }
  ' | LC_ALL=C sort -V | tail -n 1)"
  if [[ -z "$selected_tag" ]]; then
    echo "error: no stable rust-vMAJOR.MINOR.PATCH tags found at $upstream_url" >&2
    return 1
  fi

  base_commit=
  peeled_commit=
  while read -r oid ref; do
    case "$ref" in
      "refs/tags/$selected_tag") base_commit="$oid" ;;
      "refs/tags/$selected_tag^{}") peeled_commit="$oid" ;;
    esac
  done <<< "$remote_refs"
  advertised_commit="${peeled_commit:-$base_commit}"
  if [[ ! "$advertised_commit" =~ ^[0-9a-f]{40}([0-9a-f]{24})?$ ]]; then
    echo "error: upstream tag $selected_tag has no valid commit identifier" >&2
    return 1
  fi
  selected_commit="$advertised_commit"
}

select_upstream_codex_source() {
  local codex_root="$1" upstream_url="$2" temporary_ref="$3" fetched_commit
  discover_upstream_codex_source "$upstream_url" || return 1
  if git -C "$codex_root" show-ref --verify --quiet "$temporary_ref"; then
    echo "error: temporary updater ref already exists: $temporary_ref" >&2
    return 1
  fi
  if ! git -C "$codex_root" fetch --no-tags "$upstream_url" "refs/tags/$selected_tag:$temporary_ref"; then
    git -C "$codex_root" update-ref -d "$temporary_ref" >/dev/null 2>&1 || true
    echo "error: cannot fetch upstream Codex tag $selected_tag" >&2
    return 1
  fi
  if ! fetched_commit="$(git -C "$codex_root" rev-parse --verify "$temporary_ref^{commit}")"; then
    git -C "$codex_root" update-ref -d "$temporary_ref" >/dev/null 2>&1 || true
    echo "error: upstream Codex tag $selected_tag does not resolve to a commit" >&2
    return 1
  fi
  if [[ "$fetched_commit" != "$advertised_commit" ]]; then
    git -C "$codex_root" update-ref -d "$temporary_ref" >/dev/null 2>&1 || true
    echo "error: upstream Codex tag $selected_tag moved between listing and fetch ($advertised_commit -> $fetched_commit)" >&2
    return 1
  fi
  selected_commit="$fetched_commit"
}

run_verified_generation() {
  local generation_root="$1"
  env -u CODEX_REPO_REF CODEX_REPO_ROOT="$generation_root" go generate ./...
}

# Accept exactly one SHA-256 per supported archive from the selected GitHub release.
release_checksums() {
  jq -er --arg tag "$1" '
    if .tag_name != $tag or .draft or .prerelease then error("unexpected Codex release") else . end |
    [.assets[] | select(.name | test("^codex-(aarch64|x86_64)-(apple-darwin|unknown-linux-musl)\\.tar\\.gz$"))] |
    if length != 4 or (unique_by(.name)|length)!=4 or (unique_by(.digest)|length)!=4
       or any(.[]; (.digest | test("^sha256:[0-9a-f]{64}$") | not))
    then error("expected four distinct Codex archive SHA-256 digests")
    else sort_by(.name)[] | (.digest | ltrimstr("sha256:")) + "  " + .name end'
}

next_sdk_version() {
  local latest="${1#v}" proposed="$2" current="$3"
  if [[ "$current" != "$latest" ]]; then
    proposed="$current" # Preserve an explicit decision on a rerun.
  fi
  if [[ "$proposed" == "$latest" || "$(printf '%s\n%s\n' "$latest" "$proposed" | sort -V | tail -1)" != "$proposed" ]]; then
    echo "Select an SDK version higher than v$latest in .github/sdk-version and record the decision." >&2
    return 1
  fi
  printf '%s\n' "$proposed"
}

# A maintainer can change the candidate version between prepare runs. Only
# reassign pending groups and unpublished versions above the last release.
assign_pending_migrations() {
  local latest="$1" candidate="$2" registry="$3" output="$4" pending since
  pending="$(jq -r --arg latest "$latest" '
    def parts: ltrimstr("v") | split(".") | map(tonumber);
    map(.available_since) | unique[] |
    select(. == "unreleased" or (test("^v[0-9]+[.][0-9]+[.][0-9]+$") and (parts > ($latest | parts))))
  ' "$registry")"
  cp "$registry" "$output"
  while read -r since; do
    if [[ -z "$since" || "$since" == "$candidate" ]] || git show-ref --verify --quiet "refs/tags/$since"; then
      continue
    fi
    # Preserve the registry's compact symbol formatting.
    sed -E "s/(\"available_since\"[[:space:]]*:[[:space:]]*)\"${since//./[.]}\"/\\1\"$candidate\"/g" "$output" > "$output.next"
    mv "$output.next" "$output"
  done <<< "$pending"
}
