# Move release settings verification to trusted Actions

This ExecPlan follows `PLANS.md` and the release boundaries described in `plans/automate-protocol-release-handoff.md`. Keep Progress, Surprises & Discoveries, Decision Log, and Outcomes & Retrospective current.

## Purpose / Big Picture

The Cloud GitHub integration cannot read main branch protection: the full settings preflight returned HTTP 403. Move that read to a trusted GitHub Actions verifier without granting Cloud administration access. A successful verification must identify the exact reviewed pull request head and current main base. Automated merge still needs all native checks and reviews. Publication still needs Quality, CLI smoke, credentialed E2E, and immutable tag checks, with an additional full settings verdict immediately before publication.

This is an infrastructure-only draft. Do not update `.github/sdk-version`, resume Codex 0.178.0, merge this pull request, create credentials or environments, change protection settings, or publish a release.

## Tracker Mapping

The user's 2026-12-16 instruction to move verification out of Cloud is tracked in this file. No Linear issue was supplied; work and communications are limited to this infrastructure review PR.

## Progress

- [x] (2026-12-16) Read repository instructions and release plan; fetched main and preserved the clean checkout at 82f9ba6434b24e10393e9eddfb673030f9dffee5.
- [x] (2026-12-16) Researched GitHub dispatch commit identity, reusable caller context, and Administration read permissions.
- [x] (2026-12-16) Implemented the trusted verifier, exact-context consumer, publication dependency, and offline failure fixtures.
- [x] (2026-12-16) All shell fixtures, nine new entry-point test groups, Actionlint 1.7.7, and `go test ./...` on Go 1.26.12 and 1.27.5 passed. Reviewed credential flow and unchanged SDK metadata.
- [x] (2026-12-16) Published `codex/trusted-release-settings` and opened draft [PR #53](https://github.com/pmenglund/codex-sdk-go/pull/53); left it unmerged. Implementation commit: `8a619ad50194256e9f6d308edb579c4f27d6cbb7`.
- [ ] Resolve the bypass-attestation design before any credential/environment setup or live verification. No setup or broader credential permission is authorized.
- [x] (2026-12-16) Addressed independent review: distinct omitted/empty/nonempty/invalid bypass diagnostics and synthetic fixtures, plus explicit authenticated Actions read through the three relevant caller jobs. New regressions failed on the prior draft and passed after the fix.
- [x] (2026-12-16) Follow-up local checks passed: all shell fixtures, twelve entry-point test groups, Actionlint 1.7.7, shell syntax, both pinned Go suites and `git diff --check`. Fresh hosted results are recorded in PR #53's checks; the design hold is independent of those results.

## Surprises & Discoveries

`workflow_dispatch` runs attach to their selected branch, not a PR head. A green run alone cannot authorize merging a PR. Bind the run's unique request name to the expected head and base, verify its repository, workflow ID/path, event, main ref, exact trusted SHA, success, and age through the Actions API, then re-read live refs.

The standard Actions token cannot be assumed to have Administration read. Independent review also invalidated this draft's initial assumption that Administration read guarantees complete bypass visibility: GitHub's Get a repository ruleset documentation says `bypass_actors` is returned only when the caller has write access to the ruleset. Reading the public rules or the ruleset endpoint is insufficient. No verified least-privilege full-attestation path has been established. The draft is blocked on that design question; do not provision a token, add write scope, or change settings. The proposed `settings-verification` environment is only an isolation boundary, not a solution to the visibility problem.

Authenticated environment reads require Actions read. Add it only through `Main.release` to `Release.settings` to `Release settings.context`, preserving job-specific reductions elsewhere. Offline fixtures can test policy and wiring, but do not establish hosted token access.

The actual requester entry point stopped at the trusted workflow lookup before dispatch, because the proposed workflow is absent on main. No full-verification run was created. The Go 1.27 automatic toolchain download hit a denied storage redirect; both pinned toolchains were instead installed outside the checkout from official archives checked against the official Go download inventory. Both test suites then passed without changing the network policy.

## Decision Log

Use manual dispatch on main for Cloud preflight and pre-merge checks, with a random request identifier and exact head/base inputs. Run no PR checkout or PR-supplied code. A consumer reads GitHub run metadata instead of treating a base-SHA run as a head-SHA check. Reject missing, failed, stale, mismatched, or moved-context evidence. Date/Author: 2026-12-16 / Codex.

Use the same trusted verifier as a reusable job after E2E and before publication. Checkout the caller's protected-main workflow SHA, never the candidate input. The proposed environment confines any separately authorized attestation credential to the verifier; its actual permission/visibility design is unresolved. Keep the publish job's existing token and immediate public tag-rules check; neither substitutes for the full verifier. Date/Author: 2026-12-16 / Codex, corrected after independent review.

Do not use a repository secret, broaden Cloud access, change native required-check names, or add self-approval. Store only non-secret context and timestamp outputs. Limit acceptance to ten minutes and recheck current main and PR refs after the run. Date/Author: 2026-12-16 / Codex.

The initial read-only credential recipe is withdrawn. Keep the full gate closed when bypass evidence is omitted, invalid, or nonempty. Document the API's visibility condition without recommending a token or write capability. Any external attestation architecture or credential change requires separate authorization and review. Grant only Actions read in the three relevant workflow jobs for the separately documented authenticated environment read. Date/Author: 2026-12-16 / Codex (independent-review follow-up).

## Outcomes & Retrospective

Implementation and follow-up local verification are complete. All shell fixtures, Actionlint 1.7.7 and both pinned Go test suites passed. Twelve test groups exercise the actual request/verify/produce commands and the publication step, including HTTP 403, missing credential, settings drift, wrong check App, omitted/empty/nonempty/invalid bypass evidence, incorrect run SHA/path/workflow/event/repository, stale/missing/future evidence, changed main/PR refs, wrong release ancestry, and publication output binding. Dedicated tests assert the exact Actions read caller chain and authenticated environment denial. The new regressions failed against the prior draft before the fixes. Full policy requirements are unchanged; errors now classify missing evidence separately from drift. SDK version, pinned upstream metadata, generated code, native required checks, E2E credential flow, and immutable publication logic are unchanged.

This plan does not claim a successful live full settings read. Live verification is blocked first on an unresolved bypass-attestation design, then on separately authorized setup and trusted-main bootstrap. A feature-branch dispatch is not acceptable evidence. The actual requester stopped before dispatch at the missing workflow lookup. The infrastructure PR must remain draft and unmerged until those boundaries are resolved and the gate is exercised end to end. No secret, protection, environment, approval or release was changed. The follow-up proposes only the explicit Actions read grants needed by the authenticated context-job read; it grants no ruleset-write capability.

Draft [PR #53](https://github.com/pmenglund/codex-sdk-go/pull/53) contains the isolated implementation on `codex/trusted-release-settings`. Its ordinary Quality checks are separate from the new trusted settings gate's pending live acceptance. The PR check results and head commit are the current hosted evidence; the draft hold remains in effect regardless of those check results.

## Context and Orientation

`.github/scripts/verify-release-settings.sh` is the authoritative full policy check: immutable tag rules and bypass actors, strict PR checks with exact GitHub App identities, administrator enforcement, force-push prevention, and protected release/e2e environments. `.github/workflows/release.yml` owns gated publication. `.codex/skills/update-codex-protocol/SKILL.md`, `WORKFLOW.md`, and `CONTRIBUTING.md` currently require the inaccessible full check in Cloud.

## Plan of Work

Add `.github/workflows/release-settings.yml` with trusted main dispatch and reusable protected-main invocation. Use a separate environment with no candidate execution and an explicit missing-secret failure. Add `.github/scripts/trusted-release-settings.py` to request a run, verify API provenance and context, and execute the full verifier from the trusted checkout. Its fixture suite must call actual command entry points with a fake GitHub CLI, including HTTP 403, missing credential, policy drift, wrong identity/SHA, stale evidence, and ref movement. Wire the suite into the existing shell-fixture discovery.

Add the reusable verification as a dependency between E2E and publication, with exact candidate/base outputs and a fresh-verdict assertion in the publish job. Update release instructions so Cloud requests trusted verification before preparation and again immediately before merge using a helper copied from trusted main, never the PR working copy. Document verified API permission/visibility facts and the unresolved attestation boundary, without a credential setup recipe. For the independent-review follow-up, add explicit bypass-state error codes and tests and the narrow authenticated Actions read caller chain.

## Concrete Steps

From the SDK root, create `codex/trusted-release-settings` from origin/main. Implement and run `bash .github/scripts/test-trusted-release-settings.sh`, `bash .github/scripts/test-release-settings.sh`, all `.github/scripts/test-*.sh`, Actionlint 1.7.7, and `go test ./...` with the pinned language toolchain when available. Inspect `git diff --check`, all new files, workflow credential boundaries, and version metadata. Stage only reviewed paths by name, commit, push, and create a draft PR to main. Do not dispatch the proposed workflow from the feature branch or merge this PR.

## Validation and Acceptance

Offline fixtures must show a successful exact-context verdict and rejection of missing/403 credentials, full-policy drift including wrong check app IDs, wrong trusted SHA/workflow identity, failed/missing/stale run evidence, changed PR head/base, and changed main. No fixture may contact GitHub or print a real credential. Actionlint must accept the workflows and existing shell suites must pass. SDK version, pinned upstream metadata, generated Go, E2E credentials, and tag creation logic must remain unchanged.

Live acceptance remains blocked on a separately reviewed and authorized method for complete fresh bypass attestation without broadening Actions or Cloud credentials. No such least-privilege path has been verified. Only after that decision may separately authorized setup and trusted-main bootstrap be considered. Live tests would need successful and failing real runs, proof of exact head/base binding, authenticated environment access, and blocked publication on bad evidence. Synthetic responses do not prove hosted visibility or authorization.

## Idempotence and Recovery

Every settings call is read-only. Requesting verification dispatches only the trusted main workflow and does not merge, approve, tag, or publish. Missing permissions, absent workflow/environment/credential, drift, stale results, or moved refs stop the operation; rerun with a new request after the maintainer fixes the cause. Do not reuse a prior verdict after a head/base change. Native protections remain the server-side merge guard; GitHub has no atomic transaction combining an external settings read with a merge, so the consumer performs a final ref read immediately before returning and the skill merges only the reviewed head.

## Artifacts and Notes

Official references: GitHub's Events that trigger workflows (dispatch runs use their selected branch SHA), Reusing workflow configurations (GitHub context belongs to the caller), and Get branch protection (fine-grained Administration read is required). The prior blocked attempt's evidence is `/workspace/codex-update-0.178.0-evidence/REPORT.md`; it is not part of the release candidate.

Independent-review evidence: [Get a repository ruleset](https://docs.github.com/en/rest/repos/rules#get-a-repository-ruleset) documents the separate write-access condition for bypass visibility; [Get an environment](https://docs.github.com/en/rest/deployments/environments#get-an-environment) lists Actions read for fine-grained authenticated requests. These facts do not establish that the draft has hosted access. No live full-attestation test was performed or implied.

## Interfaces and Dependencies

Use Python 3 standard library, Bash, jq, Git, authenticated GitHub CLI, and the repository's pinned checkout action. `SETTINGS_READ_TOKEN` remains an inert draft placeholder with no approved permission recipe; do not provision it or add write scope. Any eventual authorized attestation must keep credentials out of Cloud, candidate tests, artifacts, logs and publication. The unresolved design and verified API facts are in `docs/trusted-release-settings.md`. This patch introduces no Go dependency or SDK release.

Revision note: Created 2026-12-16 for the explicitly authorized infrastructure draft; the 0.178.0 release remains stopped.

Revision note: Implementation and offline verification completed 2026-12-16; recorded the actual fail-closed requester result and separate setup/live-review hold.

Revision note: Recorded the published draft handoff on 2026-12-16. No merge or release was requested or performed.

Revision note: Addressed both independent-review findings on the existing draft branch on 2026-12-16. Withdrew the unsupported read-only credential recipe; full bypass attestation remains a design blocker. No credentials, repository settings or approvals were changed, and no ruleset-write capability was added.
