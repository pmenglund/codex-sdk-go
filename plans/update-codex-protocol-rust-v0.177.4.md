# Update the SDK to Codex 0.177.4

Maintain this release plan according to `PLANS.md`.

## Purpose / Big Picture

Give Go users a release tested against the official Codex 0.177.4 CLI. Callers can check `protocol.GeneratedCodexVersion` and keep using the 0.177.x CLI series. Verify that a real CLI can run, interrupt and archive work through the SDK.

## Tracker Mapping

Under `WORKFLOW.md`, `plans/update-codex-protocol-rust-v0.177.4.md` tracks this release from source selection through verification and protected publication.

## Progress

- [x] (2026-12-13 21:41Z) Fetched full SDK history and tags, checked the stable upstream commit and GitHub protections, and created `codex/update-protocol-v0.177.4` from clean `origin/main` at `47a6d1cca35b3709c8bc7e12f4b24e82c97000a9`.
- [x] (2026-12-13 21:43Z) Regenerated nine files, updated the SDK and CLI pins and four checksums, and verified the public packages against v0.177.3.
- [x] (2026-12-13 21:43Z) Moved the 0.177.3 notes intact, checked 12 distinct ordered headings, local links, anchors and example paths, and documented the CLI change.
- [x] (2026-12-13 21:43Z) Regenerated the migration guide without changes. The baseline check and both consumer test suites passed.
- [x] (2026-12-13 21:44Z) Passed the full updater verification on macOS arm64, including both generations, the official CLI comparison, local-provider tests and both Go toolchains.
- [x] (2026-12-13 21:45Z) Completed independent QA review with no actionable findings and recorded the v0.177.4 candidate for protected publication.

## Surprises & Discoveries

Both upstream commits have the same Git tree for `codex-rs/app-server-protocol/schema/json`, `c429dd90421c8cb2c2666d2901cb08733cd0a6a5`. The CLI still changes behavior. In upstream commit `3700437a8c`, `codex-rs/app-server/src/thread_sample.rs` drops the code that carried the source turn's access program into composer predictions. Upstream tests in `codex-rs/app-server/tests/suite/v2/thread_sample_daybreak.rs` expect predictions to omit that selection for both completed and active turns.

## Decision Log

On 2026-12-13 Codex chose SDK v0.177.4 because it matches the stable upstream release and exceeds the latest annotated SDK tag v0.177.3. Of 2,969 exported declarations, only the values of `protocol.GeneratedCodexVersion` and `protocol.GeneratedCodexCommit` changed. A byte comparison after replacing the two identifiers confirmed identical public package code, including defaults, method values, interfaces and callbacks. All 110 client requests, 10 server requests, one client notification and 88 server notifications are unchanged. The 523 union schemas and 103 opaque fields also match, so keep the existing generator approvals and adapters.

On 2026-12-13 Codex retained the 25 automatic and 215 manual mappings across 17 groups, all first available in v0.177.3. The 0.177 line counts once toward the three published minor versions required for removal review. No candidate is eligible and users upgrading from v0.177.3 need no source edits.

## Outcomes & Retrospective

Both clean generations and the official CLI reproduced all nine generated files. The stable schema SHA-256 remains `7d548facf0f8d2b5b8412d0d149c9db22fe16812f67caa40ed7cf21cc3506884`. The checksum-verified CLI passed cancellation, archive and summary tests with a local provider. The script fixtures, formatting, actionlint, Staticcheck and migration checks passed. Go 1.26.12 and 1.27.5 passed vet, unit, race and consumer tests, including the preview, exact edits and clean second pass. Both vulnerability scans reported no vulnerabilities.

QA confirmed the changes are confined to generated metadata, release pins and documentation. The composer prediction behavior was checked against upstream source and regression test expectations. The SDK smoke tests do not exercise that CLI feature.

The [v0.177.4 tag reference](https://api.github.com/repos/pmenglund/codex-sdk-go/git/ref/tags/v0.177.4) is the planned publication record. After publication, follow `object.url` to the immutable annotation for the tested SDK commit, Codex source, schema digest and Actions run.

## Context and Orientation

`internal/codegen` reads the stable JSON schemas from the selected Rust source to produce Go wire types in `protocol` and remote procedure calls in `rpc`. The root `codex` package uses these for thread and turn operations. The updater compares alternative JSON shapes (unions), untyped fields and public declarations against the last published SDK. The previous release is recorded in `plans/update-codex-protocol-rust-v0.177.3.md`.

## Plan of Work

First, regenerate from the pinned source. Check every changed method, default, field, interface, callback and method value. Review the four archive checksums and version in `.github/codex/` and the SDK version in `.github/sdk-version`. If the inventory changes, review the actual shapes and test any necessary generator or adapter changes before approving a new digest.

Next, check `internal/migrations/registry.json` and the generated `MIGRATIONS.md`. Preserve deprecated names unless their removal is explicitly approved. Move the 0.177.3 instructions to the start of the history in `UPGRADING.md`, keep a single current step in `README.md` and check both links.

Finally, compare two clean generations and the official CLI with the prepared files. Run the local test matrix and independent review before staging named paths and opening a pull request to `main`. Finish the implementation record here before merge. GitHub Actions records publication separately.

## Concrete Steps

Run from the SDK root with Git, Go, jq and authenticated GitHub CLI access. Set `CODEX_REPO_ROOT` to a local openai/codex checkout. Inspect every dirty path before using `--allow-dirty`. The initial path is this plan.

    git status --short --branch
    git fetch --tags origin
    updater=.codex/skills/update-codex-protocol/scripts/update_codex_protocol.sh
    sha=50c90d2e9294930c2a5ee77eb106498f1e2a096e
    "$updater" check
    .github/scripts/verify-release-settings.sh
    "$updater" prepare --expect "$sha" --allow-dirty
    git diff v0.177.3 -- ':(top,glob)*.go' protocol rpc
    go run ./internal/migrations -write
    go run ./internal/migrations -check -base origin/main
    GOTOOLCHAIN=go1.26.12 go test -count=1 ./internal/migrations
    GOTOOLCHAIN=go1.27.5 go test -count=1 ./internal/migrations
    git status --short --branch
    "$updater" verify --expect "$sha" --allow-dirty
    git diff --check

## Validation and Acceptance

Expect matching source and CLI schema digests, byte-identical generated files and passing local-provider tests for cancellation, archive and turn summaries. Require green formatting, script fixtures, migration checks, actionlint, Staticcheck, vet, unit and race tests and vulnerability scans. The consumer fixture must compile before and after the exact expected rewrite, with a read-only preview and empty second pass.

Wait for Go 1.26, Go 1.27, Coverage report, codecov/project and codecov/patch on the pull request. Recheck release settings before merging and delete the remote feature branch after merge. Follow the `Main` run on that merge through validation, Quality, CLI smoke, trusted end-to-end tests and publication. Fetch tags and compare `git rev-parse 'v0.177.4^{commit}'` with the merge and `git tag -l --format='%(contents)' v0.177.4` with the run and pinned metadata.

## Idempotence and Recovery

Reuse this branch and edit the same upgrade step on reruns. Review a moved target afresh. Stop for protection drift, required approval or failed checks. Never push main directly, approve deployments or create or move release tags locally. A manual Release retry must use the exact failed candidate or a reviewed corrective merge retaining the unpublished version. Correct a published release with a higher version.

## Artifacts and Notes

The [upstream release](https://github.com/openai/codex/releases/tag/rust-v0.177.4) resolves to `50c90d2e9294930c2a5ee77eb106498f1e2a096e`. The previous SDK used `58a34cdec07973026e933ce8ee6d436df11d22b9`. The read-only maintainer preflight returned `Release settings verified.`

## Interfaces and Dependencies

Use Go 1.26.12 and 1.27.5. Preserve `rpc.ClientRequests`, `rpc.ServerRequestHandler`, high-level callbacks and the existing module dependencies. Use the official checksum-verified binary to test the CLI.

Completed the local record on 2026-12-13 with compatibility, verification and QA evidence for the protected release.
