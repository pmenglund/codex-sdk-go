#!/usr/bin/env bash
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
source .github/scripts/codex-updater-source.sh

scratch="$(mktemp -d)"
trap 'rm -rf "$scratch"' EXIT
jq -Rn '{tag_name:"rust-v1.2.3",assets:[inputs | split("  ") | {name:.[1],digest:("sha256:"+.[0])}]}' < .github/codex/checksums.txt > "$scratch/release"
release_checksums rust-v1.2.3 < "$scratch/release" > "$scratch/checksums"
diff -u .github/codex/checksums.txt "$scratch/checksums"
for mutation in '.draft=true' '.prerelease=true' '.tag_name="wrong"' '.assets|=.[1:]' '.assets += [.assets[0]]' '.assets[0].digest=null' '.assets[1].digest=.assets[0].digest' '.assets[1].digest="sha256:bad"'; do
  if jq "$mutation" "$scratch/release" | release_checksums rust-v1.2.3 >/dev/null 2>&1; then
    echo "accepted invalid release $mutation" >&2
    exit 1
  fi
done
[[ "$(next_sdk_version v0.100.3 0.101.0 0.100.3)" == 0.101.0 ]]
[[ "$(next_sdk_version v0.100.3 0.100.2 0.105.0)" == 0.105.0 ]]
for proposed in 0.100.2 0.100.3; do
  if next_sdk_version v0.100.3 "$proposed" 0.100.3 >/dev/null 2>&1; then
    echo "selected an ambiguous SDK version" >&2
    exit 1
  fi
done
