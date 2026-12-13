#!/usr/bin/env bash
set -euo pipefail

# Use the same compiler pins as the Quality matrix, including Staticcheck's reader.
pins="$(awk -F'"' '/^ +go-version: "/ {print "go" $2}' .github/workflows/tests.yml)"
low="$(head -1 <<< "$pins")"
high="$(tail -1 <<< "$pins")"
[[ "$low" == go1.26.* && "$high" == go1.27.* ]] || { echo "Missing Quality Go version pins" >&2; exit 1; }
export GOTOOLCHAIN="$low"
unformatted="$(git ls-files --cached --others --exclude-standard -z -- '*.go' | xargs -0 gofmt -l)"
if [[ -n "$unformatted" ]]; then
  echo "$unformatted" >&2
  exit 1
fi
.github/scripts/validate-codex-metadata.sh
for fixture in .github/scripts/test-*.sh; do bash "$fixture"; done
go run ./internal/migrations -check -base origin/main -release
go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.7
go run honnef.co/go/tools/cmd/staticcheck@v0.8.1 ./...
for GOTOOLCHAIN in "$low" "$high"; do
  go version
  go vet ./...
  go test -count=1 ./...
  go test -race ./...
  go run golang.org/x/vuln/cmd/govulncheck@v1.3.0 ./...
done
git diff --check
git diff --cached --check
