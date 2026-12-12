# Update the SDK to Codex 0.177.3

Maintain this release plan as described in `PLANS.md`.

## Purpose / Big Picture

Give Go callers bindings for the stable Codex 0.177.3 app-server and a tested way to migrate from v0.175.0. Verify that the official CLI and source export agree and that existing calls keep their wire behavior where supported.

## Tracker Mapping

Under `WORKFLOW.md`, `plans/update-codex-protocol-rust-v0.177.3.md` tracks generation, compatibility, verification and protected publication.

## Progress

- [x] (2026-12-12 18:23Z) Verified upstream, SDK tags, CLI archive digests, Rust pin and GitHub protections. Created `codex/update-protocol-v0.177.3` at clean `origin/main` commit `73825ecbe3e4e6947a08249db46e49c44561004b`.
- [x] (2026-12-12 18:28Z) Compared the checksum-verified CLI exports, source inventory and generated Go preview. Reviewed every changed union and all opaque field changes.
- [x] (2026-12-12 18:29Z) Checked public APIs, regression tests against the official CLI preview, all four archive checksums, release version, migration guide and upgrade notes.
- [x] (2026-12-12 18:31Z) Both source generations, CLI comparison, seven CLI integration tests, vet, unit, race and migration tests passed. Vulnerability scans blocked the original Go pins.
- [x] (2026-12-12 18:35Z) Passed the full Go 1.26.12 updater, Go 1.27.5 vet, unit, race and vulnerability checks, both migration suites and the verified CLI tests. The nine generated files match the official CLI preview byte for byte.
- [x] (2026-12-12 18:37Z) Architecture, security and QA reviews found no actionable issues. Additional consumer checks verified the exact plan values and full and absent HTTP endpoint round trips on both Go versions.
- [x] (2026-12-12 18:41Z) Merged [PR #49](https://github.com/pmenglund/codex-sdk-go/pull/49) after all three [required checks](https://github.com/pmenglund/codex-sdk-go/actions/runs/49011153779) passed.
- [x] (2026-12-12 18:44Z) Verified all seven [Release jobs](https://github.com/pmenglund/codex-sdk-go/actions/runs/49011438949), including authenticated E2E and publication. Confirmed the annotated tag points to the tested merge.

## Surprises & Discoveries

The consumer migration registry landed after v0.175.0. Its pending entries get their first published version with this SDK.

The old manual type failed production schema coverage with `Turn missing: clientTurnId`. The new regression tests failed to compile against the old bindings. Upstream renamed the turn object in the list schema, but its definition is identical to `Turn`. The stable `turn/start` parameters do not accept `clientTurnId`. The stable schema does not expose a metadata page on list turns or a metadata listing method.

Go 1.26.11 and 1.27.4 reached GO-2026-7052, GO-2026-7051 and GO-2026-7049 in HTTP code. The Go 1.27.4 scan also reported GO-2026-7038 in JSON handling.

## Decision Log

On 2026-12-12 Codex raised the supported Go patch levels to 1.26.12 and 1.27.5, the fixed versions identified by govulncheck. Update the module and consumer fixture, keep both Quality jobs, run Staticcheck with Go 1.26.12 and rerun both scans. Document the toolchain requirement for downstream builds.

On 2026-12-12 Codex selected v0.177.3 because it matches the highest stable upstream version and exceeds the latest annotated SDK tag, v0.175.0. Keep all deprecated declarations. No published migration has reached three distinct SDK minor versions. Use Rust 1.99.1 with incremental compilation disabled to limit local disk usage.

On 2026-12-12 Codex reviewed the change from 519 to 523 unique unions. The source and official binary produced identical canonical entries. Thirteen entries changed and four appeared. The three RPC envelopes and MCP elicitation request retain their variants. Their definitions incorporate new fields and remove redundant double format labels on number schemas. Three dynamic tool shapes accept an optional output schema. Two exporter shapes add the gateway string. Two thread item shapes and two nested image variants clarify that input paths belong to the source machine. Existing raw JSON wrappers preserve these values. Two nullable item view descriptions now mention experimental metadata. Two definitions of the new metadata record generate a single discriminated union with four known variants and unknown-value preservation. Approve `037d0f4bcdd22b410b3c59168f2c83b5cc90793534379abb93f7b29ab21ffa5d`. The opaque inventory retains all 103 entries and its previous hash.

On 2026-12-12 Codex kept `ThreadTurnsListResponse.Data` as `[]Turn` with a schema comparison to catch divergence. The 110 client requests, 10 server requests, 88 server notifications and one client notification have unchanged variants. The only public Go source changes between v0.175.0 and the base were 25 inline fix directives and their comment separators. Existing method values, callbacks, interfaces and embedded aliases remain intact. Callers using unkeyed literals for Turn, ConfigRequirements or MCPServerStatus should name fields. Positional rewrites require checking each value. Keep optional provider lists distinct from explicit empty lists. Treat MCP endpoint URLs as sensitive because they can include a query.

## Outcomes & Retrospective

GitHub Actions published [v0.177.3](https://github.com/pmenglund/codex-sdk-go/tree/v0.177.3). The annotated tag object `5c4c509144a7d37da32ac68f95afe9bb0a56b47f` resolves to `f6b08105ac0477a65f6f96d608fffb38361e4def`, the PR merge and Release head. The [pinned CLI smoke tests](https://github.com/pmenglund/codex-sdk-go/actions/runs/49011438947) passed on the same commit.

The official CLI preview passed the turn, metadata, provider policy and MCP endpoint tests. All 17 migration groups first shipped in v0.177.3, including 25 automatic fixes and 215 manual mappings. The previous upgrade section moved intact. The 11 upgrade headings are unique, in descending order and linked from the current release. Both patched Go toolchains reported no vulnerabilities. The release tag scripts, module consistency check and actionlint passed.

## Context and Orientation

`internal/codegen` turns JSON schemas from the Rust CLI into Go types in `protocol` and request methods in `rpc`. The root `codex` package adapts these to threads, turns and callbacks. The generator records hashes of alternative JSON shapes (unions) and untyped fields (opaque interfaces) so changed shapes require review. The previous release is documented in `plans/update-codex-protocol-rust-v0.175.0.md`.

## Plan of Work

Compare the previous and new CLI exports. Review changed shapes before updating hashes in `internal/codegen/main.go`. Fix generation at its source and test affected JSON, method signatures and adapters. Compare with `git diff v0.175.0`, including the public API changes already on main.

Pin the four official archives in `.github/codex` and the SDK version in `.github/sdk-version`. Set pending entries in `internal/migrations/registry.json` to v0.177.3. Move the 0.175.0 notes into `UPGRADING.md`, update the README and check links. Keep review evidence here and large build artifacts outside the repository.

## Concrete Steps

Run at the repository root with a local openai/codex checkout in `CODEX_REPO_ROOT` and a reusable temporary `CARGO_TARGET_DIR`. Check every dirty path before repeating the updater. Use `CODEX_PRINT_UNION_INVENTORY=1` and `CODEX_PRINT_OPAQUE_INTERFACE_INVENTORY=1` to inspect changes.

    git status --short --branch
    GOTOOLCHAIN=go1.26.12 .codex/skills/update-codex-protocol/scripts/update_codex_protocol.sh --allow-dirty
    go run ./internal/migrations -write
    go run ./internal/migrations -check -base origin/main -release
    GOTOOLCHAIN=go1.26.12 go test -count=1 ./internal/migrations
    GOTOOLCHAIN=go1.27.5 go test -count=1 ./internal/migrations
    .github/scripts/sdk-release-tag.sh
    .github/scripts/validate-release-tag.sh "$(.github/scripts/sdk-release-tag.sh)"

Rerun the updater on the finished changes. Check Go 1.27.5 with `go vet ./...`, `go test ./...`, `go test -race ./...` and `go run golang.org/x/vuln/cmd/govulncheck@v1.3.0 ./...`. Run the local provider tests from `.github/workflows/runtime-smoke.yml` using the checksum-verified binary. Review and stage only the named release files. Push the feature branch and open a pull request to main.

## Validation and Acceptance

Both generations must agree and identify the verified commit. Require passing schema checks, fixtures, formatting, vet, unit and race tests, Staticcheck, vulnerability scans and migration tests. Verify that automatic fixes rewrite a consumer once and leave the second pass empty. Require Go 1.26, Go 1.27 and Coverage report before merging. Confirm Release passes Quality and authenticated E2E and publishes an annotated tag resolving to the tested merge.

## Idempotence and Recovery

Reuse the branch and existing upgrade step for reruns. Stop on source drift or failed checks. Retry failed publication only at the failed candidate or a reviewed corrective merge with the same unpublished version. Only GitHub Actions may publish tags. Preserve published versions and release a higher version for any subsequent correction.

## Artifacts and Notes

The [upstream release](https://github.com/openai/codex/releases/tag/rust-v0.177.3) resolves to `58a34cdec07973026e933ce8ee6d436df11d22b9`. GitHub restricts both release environments to protected branches and ruleset 20775618 blocks deletion and rewriting of v* tags without bypass actors.

## Interfaces and Dependencies

Use the pinned Go 1.26.12 and 1.27.5 toolchains. Check the full `rpc.ClientRequests` and `rpc.ServerRequestHandler` interfaces, generated aliases, method values and callbacks. Preserve package boundaries and existing dependencies.

Completed on 2026-12-12 after verifying publication of the first release with the generated migration guide.
