#!/usr/bin/env bash
set -euo pipefail

script_dir="$(dirname "$(realpath "${BASH_SOURCE[0]}")")"
sdk_root="$(realpath "$script_dir/../..")"
cd "$sdk_root"
source "$script_dir/codex-updater-source.sh"

temp_dir="$(mktemp -d)"
trap 'rm -rf "$temp_dir"' EXIT
remote="$temp_dir/upstream.git"
seed="$temp_dir/seed"
checkout="$temp_dir/checkout"

git init -q --bare "$remote"
git init -q "$seed"
git -C "$seed" config user.name test
git -C "$seed" config user.email test@example.com
mkdir -p "$seed/codex-rs"
printf 'first\n' > "$seed/codex-rs/version"
git -C "$seed" add .
git -C "$seed" commit -qm first
lightweight_commit="$(git -C "$seed" rev-parse HEAD)"
git -C "$seed" tag rust-v1.2.3
printf 'second\n' > "$seed/codex-rs/version"
git -C "$seed" commit -qam second
annotated_commit="$(git -C "$seed" rev-parse HEAD)"
git -C "$seed" tag -am release rust-v1.3.0
git -C "$seed" tag rust-v9.0.0-beta
git -C "$seed" tag rust-v99.0.0junk
git -C "$seed" remote add origin "$remote"
git -C "$seed" push -q origin HEAD 'refs/tags/*'
git clone -q "$remote" "$checkout"
git -C "$checkout" tag rust-v9.9.9 "$lightweight_commit"

failures=0
temporary_ref=refs/codex-sdk-go/updater/fixture
if select_upstream_codex_source "$checkout" "$remote" "$temporary_ref"; then
  if [[ "$selected_tag" != rust-v1.3.0 || "$selected_commit" != "$annotated_commit" ]]; then
    echo "source selection used $selected_tag at $selected_commit instead of upstream rust-v1.3.0 at $annotated_commit" >&2
    failures=$((failures + 1))
  fi
else
  echo "source selection failed unexpectedly" >&2
  failures=$((failures + 1))
fi
generation_root="$temp_dir/verified-worktree"
git -C "$checkout" worktree add --detach -q "$generation_root" "$selected_commit"
if [[ "$(git -C "$generation_root" rev-parse HEAD)" != "$annotated_commit" || ! -d "$generation_root/codex-rs" ]]; then
  echo "verified worktree does not contain the advertised upstream commit" >&2
  failures=$((failures + 1))
fi

mkdir -p "$temp_dir/fakebin"
cat > "$temp_dir/fakebin/go" <<'FAKE_GO'
#!/usr/bin/env bash
printf '%s|%s|%s\n' "$*" "${CODEX_REPO_REF-<unset>}" "${CODEX_REPO_ROOT-<unset>}" >> "$FAKE_GO_LOG"
FAKE_GO
chmod +x "$temp_dir/fakebin/go"
cat > "$temp_dir/fakebin/cargo" <<'FAKE_CARGO'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$FAKE_CARGO_LOG"
FAKE_CARGO
chmod +x "$temp_dir/fakebin/cargo"
export FAKE_GO_LOG="$temp_dir/go.log"
export FAKE_CARGO_LOG="$temp_dir/cargo.log"
export CODEX_REPO_REF=rust-v9.9.9
export PATH="$temp_dir/fakebin:$PATH"
run_verified_generation "$generation_root"
run_verified_generation "$generation_root"
expected="generate ./...|<unset>|$generation_root"
if [[ "$(wc -l < "$FAKE_GO_LOG")" -ne 2 ]] || ! [[ "$(sed -n '1p' "$FAKE_GO_LOG")" == "$expected" && "$(sed -n '2p' "$FAKE_GO_LOG")" == "$expected" ]]; then
  echo "generation inherited CODEX_REPO_REF or used the wrong worktree:" >&2
  cat "$FAKE_GO_LOG" >&2
  failures=$((failures + 1))
fi
git -C "$checkout" worktree remove --force "$generation_root"
git -C "$checkout" update-ref -d "$temporary_ref"

# A newer lightweight tag must sort above the annotated tag. Local-only tags
# remain irrelevant, and a successful fetch leaves only the updater-owned ref.
git -C "$seed" tag rust-v1.10.0 "$lightweight_commit"
git -C "$seed" push -q origin refs/tags/rust-v1.10.0
if select_upstream_codex_source "$checkout" "$remote" "$temporary_ref"; then
  if [[ "$selected_tag" != rust-v1.10.0 || "$selected_commit" != "$lightweight_commit" ]]; then
    echo "newer lightweight tag resolved incorrectly: $selected_tag at $selected_commit" >&2
    failures=$((failures + 1))
  fi
  git -C "$checkout" update-ref -d "$temporary_ref"
else
  echo "newer lightweight upstream tag was not selected" >&2
  failures=$((failures + 1))
fi

assert_selection_failure() {
  local label="$1" upstream="$2" expected_error="$3"
  local output="$temp_dir/$label.log"
  if select_upstream_codex_source "$checkout" "$upstream" "$temporary_ref" >"$output" 2>&1; then
    echo "$label unexpectedly selected a source" >&2
    failures=$((failures + 1))
  elif [[ "$(cat "$output")" != *"$expected_error"* ]]; then
    echo "$label produced the wrong error:" >&2
    cat "$output" >&2
    failures=$((failures + 1))
  fi
  if git -C "$checkout" show-ref --verify --quiet "$temporary_ref"; then
    echo "$label left an updater-owned ref" >&2
    failures=$((failures + 1))
    git -C "$checkout" update-ref -d "$temporary_ref"
  fi
}

git init -q --bare "$temp_dir/no-stable.git"
git -C "$seed" push -q "$temp_dir/no-stable.git" refs/tags/rust-v9.0.0-beta refs/tags/rust-v99.0.0junk
assert_selection_failure no-stable "$temp_dir/no-stable.git" 'no stable rust-vMAJOR.MINOR.PATCH tags'
assert_selection_failure unreachable "$temp_dir/missing.git" 'cannot list upstream Codex tags'

# Move the selected tag after ls-remote reports it and before fetch reads it.
# This exercises the commit comparison rather than relying on timing.
real_git="$(command -v git)"
mkdir -p "$temp_dir/git-wrapper"
cat > "$temp_dir/git-wrapper/git" <<'WRAPPED_GIT'
#!/usr/bin/env bash
set -euo pipefail
if [[ "${MOVE_TAG_ON_FETCH:-}" == 1 && "${3:-}" == fetch && "${4:-}" == --no-tags ]]; then
  "$REAL_GIT" -C "$MOVE_SEED" tag -f rust-v1.10.0 "$MOVE_TARGET" >/dev/null
  "$REAL_GIT" -C "$MOVE_SEED" push -q --force origin refs/tags/rust-v1.10.0
fi
args=("$@")
for index in "${!args[@]}"; do
  if [[ "${args[$index]}" == https://github.com/openai/codex.git && -n "${UPSTREAM_OVERRIDE:-}" ]]; then
    args[$index]="$UPSTREAM_OVERRIDE"
  fi
done
exec "$REAL_GIT" "${args[@]}"
WRAPPED_GIT
chmod +x "$temp_dir/git-wrapper/git"
export REAL_GIT="$real_git" MOVE_SEED="$seed" MOVE_TARGET="$annotated_commit" MOVE_TAG_ON_FETCH=1
original_path="$PATH"
PATH="$temp_dir/git-wrapper:$original_path" assert_selection_failure moved-tag "$remote" 'moved between listing and fetch'
unset MOVE_TAG_ON_FETCH

# Exercise the real updater's early failure paths. Its canonical GitHub URL is
# redirected by the fake Git executable, so this remains an offline fixture.
updater="$sdk_root/.codex/skills/update-codex-protocol/scripts/update_codex_protocol.sh"
mkdir -p "$temp_dir/updater-tmp"
assert_updater_failure() {
  local label="$1" upstream="$2" expected_error="$3"
  local output="$temp_dir/updater-$label.log"
  : > "$FAKE_GO_LOG"
  rm -f "$FAKE_CARGO_LOG"
  if CODEX_REPO_ROOT="$checkout" UPSTREAM_OVERRIDE="$upstream" TMPDIR="$temp_dir/updater-tmp" PATH="$temp_dir/git-wrapper:$PATH" \
    bash "$updater" prepare --allow-dirty >"$output" 2>&1; then
    echo "updater unexpectedly succeeded for $label" >&2
    failures=$((failures + 1))
  elif [[ "$(cat "$output")" != *"$expected_error"* ]]; then
    echo "updater produced the wrong $label error:" >&2
    cat "$output" >&2
    failures=$((failures + 1))
  fi
  if [[ -s "$FAKE_GO_LOG" || -e "$FAKE_CARGO_LOG" ]]; then
    echo "updater reached generation or Cargo after $label failure" >&2
    failures=$((failures + 1))
  fi
  if [[ -n "$(git -C "$checkout" for-each-ref --format='%(refname)' refs/codex-sdk-go/updater)" || -n "$(find "$temp_dir/updater-tmp" -name 'codex-sdk-go-upstream.*')" ]]; then
    echo "updater left a temporary ref or worktree after $label failure" >&2
    failures=$((failures + 1))
  fi
}

before="$(git status --porcelain)"
CODEX_REPO_ROOT="$checkout" UPSTREAM_OVERRIDE="$remote" PATH="$temp_dir/git-wrapper:$PATH" \
  bash "$updater" check --expect "$annotated_commit" > "$temp_dir/check.log"
grep -Fq "Protocol update available" "$temp_dir/check.log"
[[ "$(git status --porcelain)" == "$before" && ! -e "$FAKE_CARGO_LOG" ]]
if CODEX_REPO_ROOT="$checkout" UPSTREAM_OVERRIDE="$remote" PATH="$temp_dir/git-wrapper:$PATH" \
  bash "$updater" check --expect "$lightweight_commit" >"$temp_dir/drift.log" 2>&1; then
  echo "accepted target drift" >&2
  exit 1
fi
grep -Fq "Upstream changed" "$temp_dir/drift.log"

assert_updater_failure no-stable "$temp_dir/no-stable.git" 'no stable rust-vMAJOR.MINOR.PATCH tags'
assert_updater_failure unreachable "$temp_dir/missing.git" 'cannot list upstream Codex tags'
git -C "$seed" tag -f rust-v1.10.0 "$lightweight_commit" >/dev/null
git -C "$seed" push -q --force origin refs/tags/rust-v1.10.0
export MOVE_TAG_ON_FETCH=1
assert_updater_failure moved-tag "$remote" 'moved between listing and fetch'
unset MOVE_TAG_ON_FETCH

if ((failures)); then
  echo "$failures updater source regression checks failed" >&2
  exit 1
fi
echo "updater source fixture passed: rust-v1.3.0 at $annotated_commit; both generations used verified worktree"
