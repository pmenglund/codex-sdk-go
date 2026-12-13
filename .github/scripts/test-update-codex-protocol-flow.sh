#!/usr/bin/env bash
set -euo pipefail

# Run the entire updater offline. Only Git and the updater's shell logic are
# real here. The separate codegen and CLI tests exercise their own boundaries.
root="$(git rev-parse --show-toplevel)"
updater="$root/.codex/skills/update-codex-protocol/scripts/update_codex_protocol.sh"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
export CODEX_REPO_ROOT="$tmp/upstream" LOG="$tmp/calls"
export GIT_CONFIG_GLOBAL="$tmp/gitconfig" GIT_CONFIG_NOSYSTEM=1
git config --global user.name Fixture
git config --global user.email fixture@example.org
git config --global "url.file://$CODEX_REPO_ROOT.insteadOf" https://github.com/openai/codex.git
git init -q "$CODEX_REPO_ROOT"
cd "$CODEX_REPO_ROOT"
schema=codex-rs/app-server-protocol/schema/json
mkdir -p "$schema"
for envelope in ClientRequest ServerRequest ClientNotification ServerNotification; do
  echo '{"oneOf":[]}' > "$schema/$envelope.json"
done
git add .
git commit -qm old
old="$(git rev-parse HEAD)"
echo '{"oneOf":[{"properties":{"method":{"enum":["fixture/new"]}}}]}' > "$schema/ClientRequest.json"
git commit -qam new
git tag -am new rust-v1.1.0
sha="$(git rev-parse HEAD)"

git init -q "$tmp/sdk"
cd "$tmp/sdk"
mkdir -p .github/{codex,scripts} internal/{codegen,migrations} protocol rpc "$tmp/bin"
cp "$root"/.github/scripts/{sdk-release-tag,validate-release-tag,codex-updater-source,check-cli-schemas}.sh .github/scripts/
cp "$root"/.github/codex/checksums.txt .github/codex/
echo 1.0.0 > .github/sdk-version
echo 1.0.0 > .github/codex/version
printf '%064d\n' 1 > .github/codex/schema.sha256
echo 'go 1.26.12' > go.mod
touch gen.go rpc/client.go
printf 'const GeneratedCodexVersion = "1.0.0"\nconst GeneratedCodexCommit = "%s"\n' "$old" > protocol/metadata_gen.go
registry=internal/migrations/registry.json
printf '[{"available_since": "v1.0.0"}]\n' > "$registry"

cat > .github/scripts/install-codex-cli.sh <<'INSTALL'
#!/usr/bin/env bash
set -eu
mkdir -p "$2"
printf '#!/usr/bin/env bash\nif [[ "$1" == --version ]]; then echo codex-cli 1.1.0; else echo export >> "$LOG"; fi\n' > "$2/codex"
chmod +x "$2/codex"
INSTALL
printf '#!/usr/bin/env bash\necho quality >> "$LOG"\n' > .github/scripts/verify-protocol-quality.sh
cat > "$tmp/bin/gh" <<'GH'
#!/usr/bin/env bash
set -eu
[[ "$*" == "api repos/openai/codex/releases/tags/rust-v1.1.0" ]]
jq -Rn '{tag_name:"rust-v1.1.0",assets:[inputs | split("  ") | {name:.[1],digest:("sha256:"+.[0])}]}' < .github/codex/checksums.txt
GH
cat > "$tmp/bin/go" <<'GO'
#!/usr/bin/env bash
set -eu
echo "$*" >> "$LOG"
case "$*" in
  "run ./internal/codegen -schema-digest "*)
    kind=cli
    if [[ "$4" == */codex-source/* ]]; then kind=source; fi
    if [[ "${DRIFT:-}" == "$kind" ]]; then printf '%064d\n' 1; else printf '%064d\n' 0; fi ;;
  "run ./internal/codegen -review "*) [[ -f "$4/protocol/metadata_gen.go" ]] ;;
  "generate ./...")
    printf 'const GeneratedCodexVersion = "1.1.0"\nconst GeneratedCodexCommit = "%s"\n' "$(git -C "$CODEX_REPO_ROOT" rev-parse HEAD)" > protocol/metadata_gen.go ;;
  "test -count=2 "*) [[ "${DRIFT:-}" != stale ]] ;;
  "run ./internal/migrations -write"|"test -count=1 "*) ;;
  *) exit 2 ;;
esac
GO
printf '#!/usr/bin/env bash\necho cargo >> "$LOG"\nexit 1\n' > "$tmp/bin/cargo"
chmod +x "$tmp/bin/"* .github/scripts/*.sh
export PATH="$tmp/bin:$PATH"
git add .
git commit -qm base
git tag -am published v1.0.0
printf '[{"available_since": "v1.0.0"}, {"available_since": "unreleased"}]\n' > "$registry"
git commit -qam pending

"$updater" check --expect "$sha" > "$tmp/check"
grep -Fq 'Protocol update available' "$tmp/check"
[[ -z "$(git status --porcelain)" && ! -e "$LOG" ]]
"$updater" prepare --expect "$sha" > "$tmp/prepare"
grep -Fxq '+fixture/new' "$tmp/prepare"
git diff --name-only HEAD > "$tmp/changed"
diff -u "$tmp/changed" - <<'EXPECTED'
.github/codex/schema.sha256
.github/codex/version
.github/sdk-version
internal/migrations/registry.json
protocol/metadata_gen.go
EXPECTED
[[ -z "$(git ls-files --others --exclude-standard)" ]]
git diff --cached --exit-code
[[ "$(<.github/sdk-version)" == 1.1.0 && "$(<.github/codex/version)" == 1.1.0 ]]
jq -e 'map(.available_since)==["v1.0.0","v1.1.0"]' "$registry" >/dev/null
echo 1.2.0 > .github/sdk-version
"$updater" prepare --expect "$sha" --allow-dirty >/dev/null
jq -e 'map(.available_since)==["v1.0.0","v1.2.0"]' "$registry" >/dev/null
git add .
"$updater" prepare --expect "$sha" --allow-dirty >/dev/null
"$updater" verify --expect "$sha" --allow-dirty >/dev/null
git diff --exit-code
[[ -z "$(git ls-files --others --exclude-standard)" ]]
grep -q '^run ./internal/codegen -review ' "$LOG"
grep -q '^test -count=2 ' "$LOG"
grep -qx export "$LOG"
grep -q -- '-tags=e2e' "$LOG"
grep -qx quality "$LOG"
for drift in source cli stale; do
  if DRIFT="$drift" "$updater" verify --expect "$sha" --allow-dirty > "$tmp/error" 2>&1; then
    echo "accepted $drift drift" >&2
    exit 1
  fi
done
[[ "$(grep -cx quality "$LOG")" == 1 && "$(grep -cx cargo "$LOG")" == 0 ]]
[[ -z "$(git -C "$CODEX_REPO_ROOT" for-each-ref refs/codex-sdk-go/updater)" ]]
echo 'updater flow fixture passed'
