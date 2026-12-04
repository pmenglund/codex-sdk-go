# Update the Codex protocol and publish SDK v0.174.0

Maintain this living ExecPlan according to `PLANS.md`. Update Progress, Surprises & Discoveries, Decision Log, and Outcomes & Retrospective as evidence arrives.

## Purpose / Big Picture

Go callers should be able to use the stable Codex 0.174.0 app-server protocol through the SDK's typed requests, notifications, and JSON payloads. Preserve existing Go callers where the wire contract permits it. Publish the SDK only after the protected merge passes the repository's official CLI integration tests.

## Tracker Mapping

Follow `WORKFLOW.md`. [COLIN-231](https://linear.app/bothnia/issue/COLIN-231/update-codex-sdk-go-protocol-and-release-to-codex-01740) tracks this standalone update in the codex-sdk project.

## Progress

- [x] (2026-12-04 09:18 PST) Confirmed the stable source, current SDK tag, GitHub protections, and authorized HTTPS access. Fast-forwarded clean main, reviewed the planner's proposal, opened COLIN-231, and created the feature branch. Verified the official macOS CLI archive and exported its stable schemas.
- [x] (2026-12-04 09:24 PST) Compared the source and official exports byte for byte. All 519 canonical union entries agree. Reviewed the 27 removed and 75 added entries, including revised nested alternatives and their enclosing bundles.
- [x] (2026-12-04 09:27 PST) Reviewed the full opaque inventory. Kept model access and provider lists typed, preserved exact JSON numbers in MCP resource metadata, and retained the legacy Gateway OAuth login result map in handwritten code. The generated inventory loses that one map and introduces no opaque types.
- [x] (2026-12-04 09:50 PST) Regenerated and inspected the protocol and RPC changes, preserved legacy call paths, added regression tests, and validated the CLI and SDK metadata.
- [x] (2026-12-04 09:50 PST) Passed the full updater, production-schema checks, both native Go toolchains, vulnerability scans, and five credential-free official CLI integration groups with the race detector.
- [x] (2026-12-04 09:57 PST) Addressed QA and architecture findings. Added callback replay tests, rejection tests for malformed search IDs, and required production-schema coverage for the manual response and notification types. Security review found no actionable issue.
- [x] (2026-12-04 10:01 PST) Repeated deterministic generation and the complete local gate, native Go 1.27.4 checks, production-schema coverage, and the credential-free integration groups after the review fixes.
- [x] (2026-12-04 10:02 PST) Staged and published the reviewed candidate as [PR #31](https://github.com/pmenglund/codex-sdk-go/pull/31). The required GitHub checks passed on the first head. Codecov patch coverage failed.
- [x] (2026-12-04 10:04 PST) Added package-level tests for the protocol codecs and the generated OAuth comment. The local CI-style coverage profile estimates 98.3% changed-line coverage, up from 69.2%, with no production changes.
- [x] (2026-12-04 10:07 PST) Passed required Quality and Codecov project and patch checks on reviewed head `537def664dd2d42107c3e3c940466f8a77f99ebf`. Merged PR #31 through protection and removed the remote update branch.
- [x] (2026-12-04 10:09 PST) Verified the automatic Release passed validation, Quality, credentialed E2E and publication. Independently confirmed the immutable annotated SDK tag resolves to the exact gated merge.

## Surprises & Discoveries

Local main lagged the remote by the protected setup-go update in PR #30. The clean fast-forward preserved both workflow changes. SSH authentication failed. Public HTTPS reads and the authenticated GitHub CLI work without editing the configured remote.

The stable export adds four account and model-provider requests and one partial search notification. Existing Gateway OAuth reads and logins now take optional parameters. Dynamic tool responses have mutually exclusive content items, structured JSON, and error messages. Other union changes include provider settings and gateway auth, account notices, Bedrock provider selection, realtime history, tool-output audio alternatives, moderation payloads, MCP registration metadata, hook failure policy, and new Codex error labels. The detailed comparison of canonical entries is under the temporary review directory.

## Decision Log

- On 2026-12-04, choose stable upstream `rust-v0.174.0` at `2d42293d1d32079068f1e4ed8aa70fdbf146ec01`. Choose SDK 0.174.0 because it is higher than the latest immutable SDK tag, v0.167.2.
- On 2026-12-04, keep the established single-file plan. Store schema exports, toolchain installation, detailed comparisons, and logs under `/private/tmp/codex-01740-review.2F6h90`.
- Preserve typed SDK declarations and the established raw JSON retention behavior where compatible. Determine concrete changes from the ordinary stable schema export. Review experimental features only when necessary to explain a stable schema difference.
- On 2026-12-04, approve union digest `237c24e206d6a79e519e2c805781a0cd42d73212309de4cb0110dca12731d77d` after matching the source-built and official CLI exports. Use existing discriminator wrappers for new tagged alternatives and a handwritten dynamic-tool reply to preserve struct literals and handler signatures while validating its untagged wire alternatives. Keep Codex error info, MCP elicitation, and stable output deferral as raw JSON. Use a typed partial search notification with a lossless request ID. Preserve no-parameter OAuth methods alongside generated optional-parameter variants.
- On 2026-12-04, approve the 103-entry opaque digest `f9d434ea723e6fd8e9ed54f7164b845be054e46adaa26627c19fb4779ee9a68c`. The exact delta from the previous 104-entry baseline is removal of generated `SanitizedGatewayOAuthLoginResponseJSON map[string]interface{}`. The equivalent handwritten map preserves Go callers, with a typed accessor for the new device prompt. Keep the former realtime voice type and constants available to existing Go code.

## Outcomes & Retrospective

SDK v0.174.0 is published for Codex 0.174.0. The Go SDK keeps legacy Gateway OAuth signatures, the login result map, existing dynamic tool handlers, and realtime voice constants. It adds typed provider operations, optional OAuth arguments and a device-prompt reader, three dynamic tool response forms, partial search notifications, and metadata fields.

The stable schema exports matched byte for byte. The local updater, the second Go compiler, the credential-free CLI checks, the protected PR, and every automatic Release job passed. The coverage follow-up demonstrated why cross-package RPC tests and direct protocol-package tests are both useful when the CI coverage profile is collected per package.

## Context and Orientation

`gen.go` invokes `internal/codegen/main.go` to export stable JSON schemas using a CLI built from upstream source. It writes types and raw-preserving JSON wrappers under `protocol/` and JSON-RPC bindings under `rpc/`. A schema union specifies alternative JSON shapes through `oneOf` or `anyOf`. The generator inventories these alternatives and untyped generated interfaces behind separate digest checks. `protocol/manual_types.go` contains handwritten types mapped to the corresponding upstream schemas. `approvals.go` and `request_callbacks.go` provide high-level approval and request adapters.

`.github/codex/version` and `.github/codex/checksums.txt` select the official CLI for trusted E2E. `.github/sdk-version` independently sets the SDK version used by `.github/workflows/release.yml`. Changing it on protected main triggers validation, the reusable Quality and Trusted E2E workflows, then annotated tag publication.

## Plan of Work

Run the bundled updater against the latest stable upstream tag. Compare its source schema export against the verified official CLI and compare the entire old and new union inventory. Review canonical JSON for each added or changed shape before approving either digest. Inspect generated types and RPC bindings for removed public fields, changed JSON keys and requiredness, changed unions, and handler and notification changes. Preserve compatibility through targeted generator support or adapters. Add focused tests for material differences and run generator tests against the production schemas.

Update all four verified CLI checksums, the CLI and SDK versions, and README where callers need migration guidance. Run the updater through two matching generations and the complete Go 1.26 gate, plus the applicable second compiler and real-CLI checks. Reviewers examine the finished change before staging. Stage reviewed paths by name and merge the reviewed head through GitHub after required checks pass. Verify the triggered Release and tag and record exact GitHub evidence. Use a protected plan-only closeout if the final publication evidence arrives after the release PR merges.

## Concrete Steps

Run from `/Users/pme/src/pmenglund/codex-sdk-go`. Use official upstream's Rust 1.99.1 in the temporary toolchain directory. Use the existing upstream Cargo target cache. Keep the command-specific HTTPS rewrite scoped to the updater. Check `git status --short --branch` before each invocation. The only dirty path before the first invocation is this plan.

    env -u CODEX_REPO_REF PATH=/private/tmp/codex-01740-review.2F6h90/rust-toolchain/bin:$PATH CODEX_REPO_ROOT=/Users/pme/src/openai/codex CARGO_TARGET_DIR=/Users/pme/src/openai/codex/codex-rs/target CARGO_NET_GIT_FETCH_WITH_CLI=true GOTOOLCHAIN=go1.26.11 GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=url.https://github.com/.insteadOf GIT_CONFIG_VALUE_0=org-14957082@github.com: .codex/skills/update-codex-protocol/scripts/update_codex_protocol.sh --allow-dirty

Set `CODEX_PRINT_UNION_INVENTORY=1` and `CODEX_PRINT_OPAQUE_INTERFACE_INVENTORY=1` to capture the full inventories on failure. Rerun both validation scripts after updating the SDK version.

    .github/scripts/sdk-release-tag.sh
    .github/scripts/validate-release-tag.sh "$(.github/scripts/sdk-release-tag.sh)"
    git diff --check

## Validation and Acceptance

All generated headers name the selected commit. New stable payloads marshal, unmarshal, and dispatch through their normal SDK interfaces, and continued older payloads retain their existing behavior. The updater reports “Generation and all quality gates passed” after format, installer fixtures, vet, unit and race tests, Staticcheck, and govulncheck. Go 1.27 verification and applicable credential-free official CLI tests pass. The protected change passes the required `Go 1.26`, `Go 1.27`, and `Coverage report` checks. The automatic Release completes every job and the annotated v0.174.0 tag resolves to the exact gated main merge.

## Idempotence and Recovery

The updater generates using detached upstream worktrees. Review dirty paths before allowing a repeat and preserve any concurrent edits. GitHub Actions creates the SDK tag. If publication fails, retain the unpublished version and dispatch only for the exact failed candidate or reviewed corrective merge. Keep published tags immutable. Report a real review or permissions blocker at the affected boundary.

## Artifacts and Notes

Base commit `b06e130be3d7950ac21e7b712d3be3c3009cf406`. The [official release](https://github.com/openai/codex/releases/tag/rust-v0.174.0) was published at 2026-12-04 02:05 UTC. Official macOS arm64 archive SHA-256 is `129aec211a2fcaffc7292fca4b7d9a413daa87b1cb562b83b31ed3058bb222d0`. Live protections require strict Quality checks on main, apply to admins, and require zero approvals. Both GitHub environments allow protected branches only and require zero reviewers. The active v* ruleset prohibits tag deletion and rewrites with no bypass actors.

`updater-final.log` records two identical generations and the full local quality gate. All generated headers point to the selected commit. Production-schema tests passed against the source export. Go 1.27.4 passed vet, unit and race tests and govulncheck. The official CLI passed feedback save, credential isolation, empty archive round trip, thread-list exclusions, and mock-provider archive round trip under the race detector.

QA identified callback integration coverage and request-ID validation gaps. The full dispatch replay now checks valid and invalid replies. Partial search accepts string and signed 64-bit integer IDs and retains the original JSON. Architecture review found that the schema check only scans `manual_types.go`. The handwritten dynamic result declaration now lives there with required coverage, while its codec remains in `dynamic_tool_result.go`. The isolated official CLI also answered the new account security and provider list reads.

`updater-reviewed.log` records the successful local gate on the final candidate, including two identical generations and a clean govulncheck result. The reviewed generator and package manifest matched after regeneration.

The first Codecov patch result exposed a coverage attribution gap. RPC integration tests exercise the protocol codecs, but CI's per-package coverage profile does not attribute those calls to the protocol package. Protocol-package fixtures now cover the decoder directly, and the generator test covers the legacy optional-parameter branch.

[PR #31](https://github.com/pmenglund/codex-sdk-go/pull/31) merged at `98bd9bbd055139c058526e18c09366bf79865622`. The [push-triggered Release](https://github.com/pmenglund/codex-sdk-go/actions/runs/47394283069) completed successfully at 2026-12-04 10:09 PST. The [v0.174.0 tag](https://github.com/pmenglund/codex-sdk-go/tree/v0.174.0) is annotated object `ac49b226ef6cb058572587081820fe6b8e9673ca`. Both `git ls-remote` and the GitHub API resolved it to that exact gated merge. The active immutable tag rules still prohibit deletion and rewrites without bypass actors.

Revision note. This closeout records the completed release and leaves the release inputs at their published versions.

## Interfaces and Dependencies

Keep the existing package boundaries and Go dependencies unless the verified schema demands a targeted change. Rust is used for the schema export. GitHub tests use the verified official CLI archive. The initial Go baseline is 1.26.11 and 1.27.4 with Staticcheck 0.8.1 and govulncheck 1.3.0.
