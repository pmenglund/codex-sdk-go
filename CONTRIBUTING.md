# Contributing to the Codex Go SDK

From the repository root, run `go test ./...` to test the SDK and the
[examples](examples). For the full set of checks, see the
[quality gates](WORKFLOW.md#quality-gates-validation--success-criteria).
See [code generation](APP.md#code-generation) before changing generated files.

## Maintaining SDK migrations

Add each deprecated public symbol in `codex`, `rpc` or `protocol` to
[`internal/migrations/registry.json`](internal/migrations/registry.json).
Use `package.Name` or `package.Owner.Member`. Group symbols that share the
same instructions, method and release window. Use `manual` with specific
steps when no safe rewrite exists. Omit `to` if there is no single replacement.
For `go_fix`, supply the replacement, add `//go:fix inline` to the old
declaration and cover it in the consumer fixture in `internal/migrations/testdata`.
Change the generator for generated declarations.

Set `available_since` to `unreleased` until release preparation. Split a
group before adding new symbols to a released group. Generate and check
[the migration guide](MIGRATIONS.md) from the repository root.

```sh
go run ./internal/migrations -write
go run ./internal/migrations -check -base origin/main
go test -count=1 ./internal/migrations
```

Use a checkout with SDK tags and complete history. During release preparation
replace pending values with the selected SDK tag, regenerate the guide and
run the check with `-release`. Count published minor versions starting
with the first tag providing each fix or manual entry. After three versions,
review dependencies and record a decision. Keep the API unless removal is
explicitly approved. For an approved removal, retain the historical mapping
and set `removed_in` to the removal release's SDK tag.

## Protocol releases

Use a full SDK checkout with tags, a local openai/codex clone in
`CODEX_REPO_ROOT`, Git, Bash, Go, jq and authenticated GitHub CLI. From the
repository root run the following commands in order, pausing to review each
result. The [release skill](.codex/skills/update-codex-protocol/SKILL.md)
describes branch creation, migration decisions and protected publication.

```bash
git fetch origin --tags
updater=.codex/skills/update-codex-protocol/scripts/update_codex_protocol.sh
"$updater" check
```

If an update exists, create the release branch and plan. Set `sha` to the
reported upstream commit. Review dirty paths before using `--allow-dirty`.

```bash
# Use trusted main code outside the candidate checkout; setup must exist first.
settings_tmp="$(mktemp -d)"
git show origin/main:.github/scripts/trusted-release-settings.py > "$settings_tmp/settings.py"
python3 "$settings_tmp/settings.py" request
"$updater" prepare --expect "$sha" --allow-dirty
# Review schema and API changes, fix adapters and update upgrade notes.
"$updater" verify --expect "$sha" --allow-dirty
```

Preparation previews the new API in isolation, then uses the strict generator.
Inspect additions and removals together. A renamed or changed declaration
appears as a removal and an addition. The report compares Go syntax and cannot
prove behavioral compatibility. An unapproved schema stops preparation. Review
the differences before changing any digest. Verification never publishes.
The [trusted settings design](docs/trusted-release-settings.md) is blocked on
complete bypass attestation. The earlier read-only token recipe is withdrawn;
do not create credentials, add write scope, or run the commands above until a
separately authorized design and live validation resolve that boundary. Omitted
bypass evidence is never an empty list or a full verdict.

## Tests and coverage

Run the tests and produce the same raw coverage profile used by CI:

```bash
go test -covermode=atomic -coverprofile=coverage.out ./...
go tool cover -func=coverage.out
```

The published [Codecov report](https://codecov.io/gh/pmenglund/codex-sdk-go)
measures handwritten implementation code. Its project and patch coverage
targets are both 80%. The exclusions in [codecov.yml](codecov.yml) are:

- `**/*_gen.go`: generated protocol and RPC source, checked through generator
  tests and deterministic regeneration.
- `examples/**/*`: runnable examples and their test helpers.
- `test/**/*`: credentialed end-to-end tests and shared test support.

Handwritten code in the root package, `rpc`, `protocol/manual_types.go`, and
`internal/codegen` remains in scope. Excluded examples still have tests in the
normal suite; credentialed end-to-end tests run in the separate Trusted E2E
workflow. The raw Go profile includes generated source, examples, and untagged
test support, so its percentage can differ from Codecov's. Include these
exclusions when reporting or comparing coverage figures.

### Benchmark turn memory

From the module root, run:

```sh
go test -run '^$' -bench '^BenchmarkTurnResultMemory$' -benchmem -benchtime=8x -count=3 .
```

Each workload replays the same short final answer through `Run` and `RunSummary`.
The delta workloads emit 100 or 10,000 text deltas. The command workloads emit
one or 32 completed commands with 32 KiB of output each. `B/op` measures total
allocation during replay and aggregation. `retained-B/result` estimates the
average live heap per completed result by sampling after garbage collection with
up to eight results reachable and again after release. The replay queue is sized to hold the full transcript.
Compare repeated samples on the same toolchain and machine. Process RSS,
the Codex subprocess, and peak memory during a live turn are outside this measurement.
