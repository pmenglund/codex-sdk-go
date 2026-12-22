# Update the SDK to Codex 0.179.0

Maintain this release plan according to `PLANS.md`.

## Purpose / Big Picture

Let Go applications use the stable Codex 0.179.x app-server. Callers can check `protocol.GeneratedCodexVersion` and exercise a turn, cancellation and archiving against the official CLI. Explain any changes needed to upgrade from SDK v0.177.4.

## Tracker Mapping

Under `WORKFLOW.md`, `plans/update-codex-protocol-rust-v0.179.0.md` tracks source selection, compatibility, validation and the protected release handoff.

## Progress

- [x] (2026-12-22 23:35Z) Fetched full SDK history and annotated tags, identified the stable upstream commit and verified GitHub release settings.
- [x] (2026-12-22 23:37Z) Created `codex/update-protocol-v0.179.0` from clean `origin/main` at `82f9ba6434b24e10393e9eddfb673030f9dffee5` and recorded this plan.
- [x] (2026-12-22 23:39Z) Reviewed the preview and stable JSON changes. Reproduced the inventory mismatch and both missing response fields with the external schema tests.
- [x] (2026-12-22 23:41Z) Reproduced lost revisions, dropped announcements and unrecognized activity records in the previous SDK. Added the two fields, approved the reviewed union inventory and regenerated nine files and release pins.
- [x] (2026-12-22 23:41Z) Passed focused protocol, RPC and external schema tests and the migration checks on both Go versions.
- [x] (2026-12-22 23:42Z) Moved the previous upgrade step intact. Checked 13 ordered upgrade headings and 26 local links, including examples and anchors.
- [x] (2026-12-22 23:44Z) Passed the complete updater verification on macOS arm64 with both Go toolchains and the official CLI.
- [x] (2026-12-22 23:45Z) Completed independent QA and security reviews and recorded the local results for the protected pull request.

## Surprises & Discoveries

SDK v0.177.4 and v0.177.3 share the 0.177 minor line. There is no published 0.178 SDK tag.

The preview covered 22 changed schema files and no changes to the 110 client requests, ten server requests, one client notification or 88 server notifications. It compared only the existing handwritten code. Running the external schema checks against the new source exposed two omissions before generation.

    ThreadResumeResponse missing: itemsRevision
    ThreadTurnsListResponse missing: itemsRevision

The 552 canonical unions (previously 523) include the updated server envelopes, hook options, gateway error, turn metadata, nested cards and nullable data. The stable bundles also list session workspace access and two default-false flags. No stable request or response references AccountSession, so these bundle-only definitions introduce no SDK login API.

## Decision Log

On 2026-12-22 Codex selected SDK v0.179.0. It matches the latest stable upstream version and is higher than the last published SDK v0.177.4. Retain deprecated APIs and preserve defaults where the new protocol allows it.

On 2026-12-22 Codex chose optional string pointers for the two revisions in `protocol/manual_types.go`. Omission and null both mean unavailable. Preserve the existing list element type. The generator already produces four raw-preserving wrappers and recognizes eight new metadata kinds. Retain the 103 approved opaque declarations. Keep the raw error and hook representations, including the optional workspace-root flag. Raw tool cards preserve omitted, null and empty fields, including schedule suggestions and provider lists.

On 2026-12-22 Codex compared 2,969 exported declarations with the candidate's 3,009. Method values, interfaces, callbacks and existing field types remain compatible. Positional literals for `ThreadResumeResponse`, `ThreadTurnsListResponse` and `ConfigRequirements` lose source compatibility when a field is added. Use keyed fields before upgrading. Review switches for the new metadata kinds and the raw `gatewaySpendLimitExceeded` error string. No deprecated symbol has a new replacement. Keep all 25 automatic and 215 manual mappings across 17 groups introduced in v0.177.3. Only the 0.177 line has shipped since then, so there are no removal candidates or dependencies to retire.

On 2026-12-22 Codex retained the existing request dispatch. Upstream `d2c5aa7731` gives a retry outside the sandbox a separate approval ID. `TestSandboxRetryGetsIndependentApproval` accepts the first request and declines the second for the same item through separate RPC replies. Upstream `1e1d715641` replays unfinished items on resume. The SDK exposes these events through the existing subscriptions and leaves cache reuse to callers. The two guides in `docs/` explain these decisions.

## Outcomes & Retrospective

Both clean generations and the official CLI reproduced the nine generated files. The stable schema SHA-256 is `b9556a3417245149f872986d6994377a6c351cec6495ac1e7cba182b8e83d504`. The verified CLI passed cancellation, archive and summary tests with a local provider. Formatting, installer and updater fixtures, migration checks, actionlint and Staticcheck passed. Go 1.26.12 and 1.27.5 passed vet, unit and race tests and reported no vulnerabilities. The migration guide was unchanged. Both consumer runs checked the preview, exact rewrite, tests and empty second pass.

QA and security reviews found no actionable issues. The retry test exercises RPC dispatch with simulated requests. The local CLI smoke tests do not force an actual sandbox retry or a mid-turn reconnect.

The [v0.179.0 tag reference](https://api.github.com/repos/pmenglund/codex-sdk-go/git/ref/tags/v0.179.0) is the planned publication record. Once published, follow `object.url` to the immutable annotation containing the exact merged SDK commit, Codex source, stable schema digest and Actions run.

## Context and Orientation

The CLI runs a local server that exchanges JSON messages with the SDK. `internal/codegen` reads stable JSON schemas at `codex-rs/app-server-protocol/schema/json` in the upstream source. It generates Go message types in `protocol/` and remote procedure calls in `rpc/`. The root `codex` package uses these to manage conversations and turns. A union accepts multiple JSON shapes. Opaque values retain data without a specific Go type.

## Plan of Work

First, run prepare against the pinned commit and compare the preview to v0.177.4. Review all four sets of request and notification methods, union alternatives, opaque values, exported declarations, defaults, interfaces, method values and callbacks. Check upstream behavior beyond schemas. If generation stops for an inventory change, inspect each difference and test the typed handling or document any necessary opaque value before updating the corresponding digest in `internal/codegen/main.go`. Rerun prepare and inspect the SDK pin, CLI version, four checksums and schema digest.

Next, test changed behavior in the affected package. Keep compatible names when possible. Track new deprecations in `internal/migrations/registry.json` in their own release group and regenerate `MIGRATIONS.md`. Count three distinct published SDK minor versions before considering removal and require explicit maintainer approval. Move the previous README upgrade section intact to the top of the history in `UPGRADING.md`. Leave one current step in `README.md` and check examples, version requirements and links in both directions.

Finally, run the full local gate, review the resulting diff independently, fix findings and complete the local record here. Stage reviewed paths by name, commit, push only the release branch and open a pull request to main. GitHub Actions owns publication.

## Concrete Steps

Work at the SDK root with Git, jq, an authenticated GitHub CLI, Go and `CODEX_REPO_ROOT` set to an openai/codex checkout. Inspect all dirty paths before each use of `--allow-dirty`. Initially only this plan is new.

    git status --short --branch
    git fetch origin --tags
    updater=.codex/skills/update-codex-protocol/scripts/update_codex_protocol.sh
    sha=def35dcf1e9d26e96d542cbe87d9db15d088cb6b
    "$updater" check
    .github/scripts/verify-release-settings.sh
    git switch --no-track -c codex/update-protocol-v0.179.0 origin/main
    git status --short
    "$updater" prepare --expect "$sha" --allow-dirty
    git diff v0.177.4 -- ':(top,glob)*.go' protocol rpc
    go run ./internal/migrations -write
    go run ./internal/migrations -check -base origin/main
    GOTOOLCHAIN=go1.26.12 go test -count=1 ./internal/migrations
    GOTOOLCHAIN=go1.27.5 go test -count=1 ./internal/migrations
    git status --short --branch
    "$updater" verify --expect "$sha" --allow-dirty
    git diff --check

## Validation and Acceptance

Expect two clean generations and the official CLI export to match the prepared Go files and stable schema digest. Check cancellation, archiving and summary output with a local provider. Require passing formatting, script fixtures, actionlint, Staticcheck, vet, unit tests, race tests and vulnerability scans. The consumer fixture must pass before and after its exact previewed rewrite and show no second-pass edits.

Wait for Go 1.26, Go 1.27, Coverage report, codecov/project and codecov/patch. Recheck release settings before merging through the pull request and deleting the remote branch. Watch `Main` on the exact merge commit through validation, Quality, CLI smoke, trusted end-to-end tests and publication. Fetch tags, compare `git rev-parse 'v0.179.0^{commit}'` with the merge and inspect `git tag -l --format='%(contents)' v0.179.0` for the tested source, digest and run.

## Idempotence and Recovery

Reuse this branch and upgrade section on retries. Review a changed upstream target afresh. Fix failed checks on the branch. Stop for changed protections or required approvals. Never approve deployments, push main directly or create or move tags locally. Retry a failed release only with its exact unchanged candidate or a reviewed corrective merge keeping the unpublished version. Use a higher version to correct a published release.

## Artifacts and Notes

The [upstream tag](https://github.com/openai/codex/releases/tag/rust-v0.179.0) resolves to `def35dcf1e9d26e96d542cbe87d9db15d088cb6b`. The previous pin was `50c90d2e9294930c2a5ee77eb106498f1e2a096e`. Preflight reported `Release settings verified.`

## Interfaces and Dependencies

Use Go 1.26.12 and 1.27.5 with the existing module dependencies. Compare `rpc.ClientRequests`, `rpc.ServerRequestHandler` and high-level callbacks with v0.177.4. Test using a checksum-verified official CLI.

Completed the local record on 2026-12-22 with the compatibility decisions, verification results and independent reviews needed for protected publication.
