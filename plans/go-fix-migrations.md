# Help SDK users migrate deprecated APIs with go fix

This approved plan follows `PLANS.md`. Keep Progress, Surprises & Discoveries, Decision Log, and Outcomes & Retrospective current during implementation.

## Purpose / Big Picture

Developers should be able to preview and apply safe SDK upgrades in their own Go module. For example, a direct call to `rpc.NewRercordTransport(t)` should become `rpc.NewRecordTransport(t)` without changing behavior. The generated guide will explain which edits remain manual and which SDK version first provides each migration.

## Tracker Mapping

`WORKFLOW.md` requires a Linear issue for this standalone feature. COLIN-241 in codex-sdk covers all four milestones. Future protocol updates use their own release ExecPlan as the tracker. This work does not select a new protocol or publish an SDK release.

## Progress

- [x] (2026-12-09 UTC) Inspect the rebased checkout at `84614ef`, both supported Go toolchains and the release workflow. Capture migration and review policy.
- [x] (2026-12-09 UTC) Record COLIN-241, recheck the working tree and create a feature branch before coding.
- [x] (2026-12-09 UTC) Prove representative safe rewrites and unchanged manual cases on both Go versions.
- [x] (2026-12-09 UTC) Build the registry, checker, generated guide and release counting tests.
- [x] (2026-12-09 UTC) Backfill public deprecations and generate the reviewed directives.
- [x] (2026-12-09 19:58 UTC) Integrate the skill and required checks. Verify both toolchains and the pinned schema.
- [x] (2026-12-09 20:03 UTC) Complete independent QA and architecture reviews and record the final checks.

## Surprises & Discoveries

In `protocol/types_gen.go`, 155 deprecated `Sanitized…JSON` names define types. Their preferred names in `protocol/fallback_gen.go` are aliases. Reversing them changes reflected names. Keep both declarations unchanged.

The Go 1.26.11 implementation of `inlineAlias` in `src/cmd/vendor/golang.org/x/tools/go/analysis/passes/inline/inline.go` lacks Go 1.27.4’s guard against renaming embedded fields. A renamed field can break a selector elsewhere. Treat renamed aliases as manual while this risk exists. Recheck both tools with the consumer fixture when support changes.

Some generated comments put `Deprecated:` on the next line of a GoDoc paragraph. Scanning only paragraph starts missed `protocol.ThreadMetadataUpdateParamsIsPinned`. The checker now detects a marker at the start of any documentation line.

## Decision Log

On 2026-12-09 the user chose tested automatic fixes wherever safe, a backfill of existing APIs, and written guidance for manual work. Preserve the 155 type definitions so programs using reflection keep their current behavior.

The user chose a registry, generated documentation and mandatory pull request checks. Retain deprecated APIs for three published SDK minor versions. Count from the first release with the automatic fix or, for manual migrations, the first release containing the generated guide entry. Earlier mentions do not count. Flag APIs for explicit review and retain them until removal is approved.

The implementation uses the existing Quality jobs and keeps the initial backfill unreleased. Changing `.github/sdk-version` starts publication on a protected main merge. The backfill leaves that file alone.

## Outcomes & Retrospective

The consumer compiled before the change and produced no rewrites. Both supported Go versions now apply 25 automatic migrations. The guide covers 215 manual migrations. Local verification passed. QA and architecture reviewers found no actionable issues. The SDK version remains 0.175.0. No remote workflow ran and the backfill is unreleased.

## Context and Orientation

The SDK exports package `codex` at the root plus `protocol` and `rpc`. The generator in `internal/codegen/main.go` writes the checked-in Go bindings. `gen.go` invokes it through `go generate`. The updater runs generation twice, then the local checks. Its skill reviews the diff, selects an SDK version and handles the protected pull request. `.github/workflows/tests.yml` supplies the required Go jobs, also called by `.github/workflows/release.yml`.

## Plan of Work

### Milestone 1. Prove what Go can safely rewrite

Add a disposable consumer test under `internal/migrations/testdata/`, driven by Go tests in `internal/migrations/`. Use a temporary module with a local `replace` to this checkout. Run the selected toolchain with `GOWORK=off`, `GOTOOLCHAIN=local` and network dependency resolution disabled after the normal dependency setup. Never rewrite the checkout. First show that the expected edits are missing without directives.

Exercise a direct call to `rpc.NewRercordTransport`, a generated `AccountGatewayOauthCancel` call and the named constant `protocol.ClientRequestKindConfigMcpServerReload`. Verify expected source and behavior on both supported Go versions. Require embedded aliases with selectors, method values, interface implementations and manual types to remain valid. A rewrite that cannot pass both versions gets manual instructions.

### Milestone 2. Track each migration and its release window

Add `internal/migrations/registry.json` and a standard-library Go command in `internal/migrations/main.go`. Use `go/parser` and `go/ast` with comments to inventory exported, deprecated declarations in production files, including fields, methods and named interface methods. Use package, owner and member to distinguish names. Check both directions against the registry. Reject duplicate, missing and stale entries, invalid targets or dates, and unapproved or missing directives. Retain history for explicitly approved removals. Compare with the PR base so deleting a declaration and its record together cannot silently bypass review.

Use distinct published stable SDK major/minor pairs from the first eligible tag onward, in numeric order. Count the first eligible version once even when the fix first ships in a patch. Ignore prereleases, repeated patches, unreleased changes and gaps. Use published SDK tags with complete history, independent of upstream Rust tags. Flag after three distinct lines and list any remaining dependencies in the review. A missing tag history must never imply eligibility.

Test the example `v0.167.2`, `v0.174.0`, `v0.175.0`. The first two lines produce no notice. After the third, report the API for review with success status. Repeat with extra patches, an unpublished candidate, earlier manual documentation and a skipped version number.

### Milestone 3. Backfill and publish the guide in the repository

Review all three packages. Inspect the 11 named constant forwards in `protocol/compatibility_gen.go`, the 10 old-spelling forwarding methods in `rpc/client_requests_gen.go` and the handwritten wrappers. Add `//go:fix inline` only for proven cases. Change `writeCompatibilityAliases` and `renderClientRequests` in `internal/codegen/main.go` for generated declarations. Preserve exact-name GoDoc and deprecation paragraphs. Assert the precise output in `internal/codegen/main_test.go`. Put handwritten directives beside their declarations, such as in `rpc/replay_transport.go`.

Generate `MIGRATIONS.md` deterministically. Include every mapping, group repeated instructions, and show preview, apply and test commands. Explain manual steps for changed behavior, fields, interface methods and renamed types. Include a working example of a narrower interface for a custom `rpc.ClientRequests` implementation. Describe the compatible intermediate SDK release for people who skipped the window. Link the guide from `README.md` and `UPGRADING.md`. Keep current and historical protocol notes in their existing locations. Add contributor commands to `CONTRIBUTING.md`.

### Milestone 4. Enforce the policy in the update and release workflows

Extend `.codex/skills/update-codex-protocol/SKILL.md` to classify each public break in the full diff, including semantic changes without a deprecation marker. Require a safe compatibility declaration where possible, manual steps otherwise, and registry and consumer evidence in the release plan and PR. Preserve the existing README rollover. Require explicit review before any removal, including checking interface obligations and generator dependencies.

Run the checker in `.codex/skills/update-codex-protocol/scripts/update_codex_protocol.sh` and both existing Quality jobs. Keep normal checks offline and credential-free. Allow pending entries in development. After the skill selects an SDK version, resolve pending entries to that candidate tag, regenerate the guide and rerun checks. Reject a version bump with unresolved entries. Only a published tag starts the counter. Handle retries without changing earlier release dates. A review notice alone never blocks a PR.

## Concrete Steps

Run from the SDK root using the pinned Go versions in `.github/workflows/tests.yml`.

    git status --short --branch
    go run ./internal/migrations -write
    go run ./internal/migrations -check
    GOTOOLCHAIN=go1.26.11 go test -count=1 ./internal/migrations ./internal/codegen
    GOTOOLCHAIN=go1.27.4 go test -count=1 ./internal/migrations ./internal/codegen

For the backfill, set `CODEX_REPO_ROOT` to the existing Codex source checkout. Verify the commit in `protocol/metadata_gen.go` again before generation. At the planning baseline the following command reproduces protocol 0.175.0. Run it twice and compare the output of the manifest command after each pass.

    CODEX_REPO_REF=e238de1bcd1053af0d24da373a37391f5dd4df63 go generate ./...
    .github/scripts/content-manifest.sh protocol rpc internal/codegen MIGRATIONS.md

Regenerate the guide twice as well. Expect identical bytes. Run the repository gates with the supported toolchains, including the existing installer and release fixtures in `.github/workflows/tests.yml`.

    go vet ./...
    go test ./...
    go test -race ./...
    GOTOOLCHAIN=go1.26.11 go run honnef.co/go/tools/cmd/staticcheck@v0.8.1 ./...
    go run golang.org/x/vuln/cmd/govulncheck@v1.3.0 ./...
    git diff --check

## Validation and Acceptance

In the consumer module, test the original code, preview with `go fix -diff -inline ./...`, apply with `go fix -inline ./...` and run `go test ./...` again. A preview with edits returns nonzero. Check the expected patch and diagnostics rather than ignoring errors. Verify that every advertised automatic fix has an example, manual cases stay unchanged and the second preview is empty. Explain that the inline pass can include other dependencies. A consumer that cannot type-check needs prerequisite manual edits or a compatible intermediate release.

Negative tests must demonstrate failure for missing coverage, stale documentation, a wrong rewrite, an unapproved deletion and an unresolved release entry. Confirm that advisory output leaves both jobs green. Run focused QA and architecture reviews after the local checks and before staging. Record findings, corrections and repeat checks here.

## Idempotence and Recovery

Render documentation in stable order. Check mode must leave the tree untouched. On unexpected generated changes, inspect the source pin and registry before rerunning. Preserve unrelated edits. If an unsafe directive ships, remove it in a corrective release, publish manual recovery steps and preserve the original tag. Users may need to revert edits already applied in their own repositories.

## Artifacts and Notes

The two generations from `e238de1bcd1053af0d24da373a37391f5dd4df63` produced the same manifest SHA-256, `3a86fc591327778f5ec9ae4368fce050a51080bb4a6b084ed3daa7c9d64a078f`. Both external schema checks passed against the locally built CLI. The original type definitions stayed byte-identical.

On Go 1.26.11 and 1.27.4 the fixture rewrote `rpc.NewRercordTransport` to `rpc.NewRecordTransport` and left the embedded alias and method value alone. Both toolchains passed vet, unit tests and race tests. The Git fixture counted three distinct annotated minor versions, ignored a lightweight tag and a patch, and reported the review without failing. Staticcheck caught a deprecated test helper. After switching to `go env GOROOT`, Staticcheck, govulncheck, actionlint and all installer, release and updater fixtures passed.

## Interfaces and Dependencies

The JSON registry groups qualified symbols and optional replacements under shared instructions, a method, a first SDK tag or `unreleased`, and an optional approved removal version. The tool uses the Go standard library. Use `-write` to render the guide and `-check` to verify it. Use `-base origin/main` to check history and `-release` to reject unresolved records. The consumer tests run through `go test` in both existing jobs.

Revision 2026-12-09. Initial draft for review after the SDK documentation split and the user’s migration policy decisions.

Revision 2026-12-09. Recorded COLIN-241 implementation, the generated comment format, deterministic generation, local checks and review outcomes.
