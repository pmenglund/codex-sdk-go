#!/usr/bin/env bash

# Shared with the offline updater fixture. The updater owns the temporary ref
# and worktree cleanup; this file only selects a source and runs generation.
select_upstream_codex_source() {
  local codex_root="$1"
  local upstream_url="$2"
  local temporary_ref="$3"
  local remote_refs advertised_commit fetched_commit base_commit peeled_commit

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
