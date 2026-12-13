# Streamline protocol releases and enforce the checks that protect them

Maintain this ExecPlan under the repository's PLANS.md.

## Purpose / Big Picture

A maintainer can check for an update without touching the SDK, review changes without compiling Rust, and verify that the official binary and upstream sources agree. One protected merge will run each required suite once and leave publication evidence in the annotated tag.

## Tracker Mapping

[COLIN-242](https://linear.app/bothnia/issue/COLIN-242/streamline-codex-protocol-updates-and-enforce-release-checks) tracks all milestones under WORKFLOW.md. This is a release tooling change, with no child issues and no SDK version change.

## Progress

- [x] (2026-12-13 02:21Z) Reviewed the planner proposal, release history and live protection settings. Started from clean origin/main bacf272, after the 0.177.3 release.
- [x] (2026-12-13 02:25Z) Replace Cargo export and add a diagnostic comparison against the last published SDK.
- [x] (2026-12-13 02:31Z) Implement check, prepare and verify with offline fixtures.
- [x] (2026-12-13 02:33Z) Route main builds once, gate publication, record evidence and verify protections.
- [x] (2026-12-13 02:39Z) Update maintainer guidance, run both local toolchains and complete QA, security and SRE review.
- [x] (2026-12-13 02:45Z) Cover updater reruns, verify Codecov verdicts and existing tag evidence, and repeat the full rehearsal after corrections.
- [x] (2026-12-13 02:50Z) Open [PR #51](https://github.com/pmenglund/codex-sdk-go/pull/51), require both verified Codecov checks on main, confirm enforcement and retest generator failure paths.

Track the final protected merge and hosted results on COLIN-242. The protected merge itself must leave the SDK version unchanged.

## Surprises & Discoveries

The upstream stable JSON directory matched the precomputed bundle and official CLI at 0.174.0, 0.175.0 and 0.177.3. An isolated two-pass comparison reproduced all nine generated files per version in 1.36–2.00 seconds of generation. The original 0.177.3 Cargo build took 206 seconds. The released SDK now uses Go 1.26.12 and 1.27.5.

The last three PRs reported Codecov via either commit statuses or checks. The Codecov app ID on the latest PR was 254. Only the two Go jobs and coverage upload were required.

The offline fixture reproduced a version override leaving a pending migration on the old candidate. Preparation now updates unpublished entries while preserving published versions. Deliberately stale generated output in a disposable clone failed verification as expected.

The first [PR run](https://github.com/pmenglund/codex-sdk-go/actions/runs/49058103296) passed both Go checks and uploaded coverage successfully. Codecov reported 85.1% project coverage and 79.3% patch coverage, below the 80% patch target. After adding both checks from app 254, GitHub listed the failing patch as required. The maintainer preflight confirmed the other protections were intact. Tests for malformed adapters, changed field defaults, failed upstream checkout and unavailable preview directories raised local codegen statement coverage to 92.7%. Both local compiler suites passed again.

## Decision Log

On 2026-12-12 Codex chose one new plan for this change. The existing release plans describe completed releases. Keep the normal main checks, with a single routing decision for release and ordinary pushes. Preserve the protected manual retry and authenticated tests. Use the annotated tag and Actions summary for publication evidence so no additional publishing permission or mutable release record is needed. Future release plans can link to the tag before merge. Require actual Codecov results while preserving existing protection settings. Stop when environments drift.

After SRE review, require Codecov project and patch results on the exact candidate before E2E. Check the full original annotation on a retry, including its run URL. Recheck tag rules just before publishing. Keep checks requiring administrator access in the maintainer preflight to avoid putting administrator credentials in Actions. QA review added offline end-to-end cases, migration reassignment and protection drift tests. Security review found no actionable regression.

## Outcomes & Retrospective

In an isolated clone, check discovered 0.177.4 at 50c90d2e9294930c2a5ee77eb106498f1e2a096e. Prepare reported no changes to 523 unions or 103 untyped declarations. A repeat produced byte-identical files. Verify passed both compiler suites, vulnerability scans, official CLI reproduction and three local-provider smoke tests. The feature checkout passed Go 1.26.12 and 1.27.5 tests, race checks, vet, Staticcheck, Actionlint, migration checks and offline fixtures. Codegen statement coverage was 92.0%. The live read-only coverage check passed on f6b0810. No SDK release files were updated in the feature checkout except the new baseline schema digest. A real publication remains a future observation. Never manufacture an SDK release to exercise the workflow.

## Context and Orientation

The root gen.go calls internal/codegen. It writes reviewed protocol and RPC declarations, rejecting changes to the approved inventories of JSON alternatives and untyped fields. The updater in .codex/skills/update-codex-protocol/scripts checks out the upstream tag in a detached temporary directory. The separate .github/sdk-version controls SDK publication. The current release.yml calls tests.yml and e2e.yml while runtime-smoke.yml independently exercises the verified CLI. Protected checks apply to pull requests.

## Plan of Work

First test direct schema reads in internal/codegen and remove Cargo invocation. Compare the stable files under codex-rs/app-server-protocol/schema/json with the verified binary tree. Provide an isolated preview and report changes in schemas, opaque declarations and public Go declarations. Keep approval checks on all writes to SDK output. Reproduce the released files with two passes.

Next split the updater into read-only discovery, preparation and verification. Verify the advertised Git commit, release metadata, version ordering, archive digests and both Go pins. Test rejection of moved sources, invalid metadata, changed schemas and stale generated output. Keep Git handoff outside the updater.

Finally route main pushes based on the committed version change. Run Quality once, require exact-commit CLI smoke before credentialed tests and publication, and put evidence in the tag and job summary. Exercise offline scripts, review Actions permissions and validate protection drift. Align APP.md, WORKFLOW.md, CONTRIBUTING.md and the skill. Review the finished changes and use a protected PR with no SDK version edits.

## Concrete Steps

From the repository root run the following with the upstream checkout in CODEX_REPO_ROOT, a complete tag history and gh access for remote checks.

    go test -count=1 ./internal/codegen
    .codex/skills/update-codex-protocol/scripts/update_codex_protocol.sh check
    for test in .github/scripts/test-*.sh; do bash "$test" || exit 1; done
    go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.7
    go vet ./...
    go test ./...
    go test -race ./...
    GOTOOLCHAIN=go1.26.12 go run honnef.co/go/tools/cmd/staticcheck@v0.8.1 ./...
    go run golang.org/x/vuln/cmd/govulncheck@v1.3.0 ./...
    git diff --check

## Validation and Acceptance

Exercise the real pinned schema and CLI in a disposable checkout, with no Cargo invocation and no generated changes. Both toolchains must pass tests, vet and scans. Test ordinary, mixed version and retry paths, including failures. Check coverage on changed lines before merging. Confirm existing tag and environment protections are preserved. The next real release should show a single matrix, CLI parity, authenticated tests and the exact merge in the published tag.

## Idempotence and Recovery

Use only reviewed paths with --allow-dirty. On failure recheck the branch and source pin, fix the underlying problem and repeat verification. Leave SDK tags untouched. Retry an unpublished release at its exact failed commit or reviewed corrective merge. Report approval drift without changing protection rules during releases.

## Artifacts and Notes

The starting SDK is v0.177.3 at f6b0810, upstream 58a34cdec07973026e933ce8ee6d436df11d22b9. Store temporary exports and coverage reports outside the checkout.

## Interfaces and Dependencies

Keep the public SDK and Go module unchanged. Use the Go standard library, Git, Bash, GitHub CLI, jq, the pinned installer and CI tools. The updater may prepare files and report differences. Only GitHub Actions may push a release tag.

Created after checking the released baseline and validating the direct-schema proof.

Updated after the first successful isolated end-to-end rehearsal to record its upstream version and boundaries.

Updated after review to record the retry fixes, release gates, test results and remaining hosted verification.

Updated after the first PR checks to document the live protection change and regression coverage.
