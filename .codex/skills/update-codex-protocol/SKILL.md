---
name: update-codex-protocol
description: Update codex-sdk-go from the latest stable upstream openai/codex Rust release, review compatibility, prove deterministic generation, run the complete local gate, and carry the reviewed change through a protected pull request to GitHub's automated E2E and publication. Use for protocol refreshes or when preparing a new codex-sdk-go release from an upstream rust-vMAJOR.MINOR.PATCH tag.
---

# Update Codex Protocol

## Local update

Use this skill only from the `codex-sdk-go` repository root.

1. Inspect `git status --short --branch`, fetch `origin` with SDK tags and use the full history. Work from a clean checkout at `origin/main` or resume the reviewed release branch. Preserve unrelated changes. Treat `.envrc` as sensitive. Never print or source it. The updater reads only `CODEX_REPO_ROOT` if needed.
2. Set `updater=.codex/skills/update-codex-protocol/scripts/update_codex_protocol.sh` and run `"$updater" check`. It reads stable upstream Rust tags, the generated version and source commit, and the latest reachable annotated SDK tag. If current with no pending change, stop without creating a plan, branch or release.
3. First check [Trusted release settings](../../../docs/trusted-release-settings.md): its complete bypass-attestation design remains blocked, and no token provisioning or write-scope addition is authorized. Do not resume an update until that boundary is separately resolved and live-validated. Once authorized, request full verification on trusted main: fetch main, copy `.github/scripts/trusted-release-settings.py` from `origin/main` to a temporary file outside the checkout with `git show`, and run `python3 "$settings_helper" request`. Record its run URL and exact main SHA. Stop if setup, access, workflow or successful evidence is missing, if bypass evidence is omitted/invalid/nonempty, or if settings drift; never substitute `--public-tag-rules`. Then create `codex/update-protocol-vMAJOR.MINOR.PATCH` and the release ExecPlan. Record the selected upstream commit as `sha`. Only pass `--allow-dirty` after classifying every dirty path as part of this release, including the new plan.
4. Run `"$updater" prepare --expect "$sha" --allow-dirty`. It verifies the fetched tag and lists changed stable schema files, RPC methods, canonical union JSON, opaque fields and exported Go declarations against the last published SDK. Save the output outside the checkout if needed. The temporary diagnostic preview cannot approve a digest or write SDK output.
5. Review all deltas, including defaults and changes to wire behavior. If the strict generator rejects a new inventory, inspect the report, implement typed handling or record an explicit opaque decision, and only then change the corresponding approved digest in `internal/codegen/main.go`. Rerun prepare. It generates from stable JSON, retrieves the four official archive digests and assigns pending migrations. It preserves an explicit higher SDK version. If the default is ambiguous, choose a higher version in `.github/sdk-version` and justify it in the plan. Never edit generated output by hand.
6. Follow [SDK migrations](#sdk-migrations). Update adapters, tests and docs. Move the prior README upgrade section intact to the start of the history in `UPGRADING.md`. Keep one current step in the README and link in both directions. Check versions, examples and anchors. Edit the existing step on reruns.
7. Inspect tracked and new files. Run `"$updater" verify --expect "$sha" --allow-dirty`. It regenerates twice in empty directories, compares the verified official CLI export with the source digest and prepared SDK, runs local-provider tests and validates both Quality toolchains. Fix failures before proceeding. A moved upstream target requires a new review.

## Publication record

Before merge, complete the implementation and verification sections of the release plan. In Outcomes, link to `https://api.github.com/repos/pmenglund/codex-sdk-go/git/ref/tags/vMAJOR.MINOR.PATCH` using the selected SDK version. Its `object.url` leads to the immutable annotation with the candidate, schema digest and Actions run. Describe this as the publication record without claiming early success. Report the verified tag and run in the final response. No follow-up documentation PR is needed.

## SDK migrations

Compare the public `codex`, `protocol` and `rpc` APIs with the last published SDK.
Check changed wire behavior, fields, interfaces, callbacks and method values
even if no declaration carries a deprecation notice. For each break, record
affected callers, a safe replacement or manual steps, and evidence in the
release ExecPlan. Explain behavior changes in the upgrade notes.

1. Keep the old API usable during migration where possible. Give it a
   `Deprecated:` paragraph and add the mapping to
   `internal/migrations/registry.json` with `available_since` set to
   `unreleased`. Separate groups with different release windows. A new
   migration must not inherit the date of an existing group.
2. Prefer `go_fix` for behavior-preserving forwards and named constant
   replacements. Put `//go:fix inline` on the old declaration. For generated
   APIs, change `internal/codegen` and its tests. Verify every fix in the
   consumer fixture under `internal/migrations/testdata`. On both pinned Go
   versions require the expected preview, exact rewrite, passing consumer
   tests and an empty second pass. Run `go test -count=1 ./internal/migrations`
   with each toolchain. Never run the fixer on a user's checkout.
3. Use `manual` when the change needs judgment or a supported toolchain can
   break valid callers. Explain the edits and what automatic fixes skip.
   Check embedded field names, interface obligations and method values.
   Keep renamed type aliases manual while Go 1.26 can rename embedded fields.
   Preserve the reflected names of the `Sanitized…JSON` definitions. Never
   annotate a preferred alias that points back to a deprecated definition.
4. Run `go run ./internal/migrations -write` and review `MIGRATIONS.md`.
   Link relevant steps from the upgrade notes. For users who skipped the
   window, identify a published intermediate SDK that still compiles their
   code. Do not promise that `go fix` can recover a removed name.
5. Fetch SDK tags and use full history. Run
   `go run ./internal/migrations -check -base origin/main`. Count three
   distinct published SDK minor versions starting with the release that
   ships the fix or first includes manual guidance in the generated guide.
   Patches within the same line and skipped version numbers do not count
   again. Report each candidate and its dependencies. Retain it unless a
   maintainer explicitly approves removal. Check interfaces and generated
   dependencies before removal, keep the historical entry with `removed_in`,
   and record the decision in the release ExecPlan.

## Protected handoff

An explicit invocation authorizes the skill to prepare and publish the reviewed feature branch and pull request. After the local update passes:

1. Run applicable independent reviews. Address actionable findings and rerun affected gates.
2. Recheck `git status`, `git diff`, and `git diff --check`. Stage only the reviewed paths by name; never use `git add .`. Verify the staged diff contains no unrelated file or secret.
3. Commit in imperative mood, push the feature branch, and open a pull request to `main`. Include the upstream tag, SDK version, compatibility decisions, ExecPlan, and validation evidence. Summarize automatic and manual migrations, consumer tests on both Go versions, and any removal decisions or pending reviews.
4. Watch both Go checks, Coverage report, codecov/project and codecov/patch. Fix failures on the branch. Immediately before merging, fetch main and copy the settings helper from `origin/main` again; never execute the PR copy for this gate. Run `python3 "$settings_helper" request --pr "$pr" --head "$reviewed_head" --base "$reviewed_base"` with the exact reviewed PR head and current main/base. Require its fresh successful exact-context verdict and record the run URL; dispatch attaches to main and is not a native head-SHA check. Missing/stale/mismatched evidence, moved head/base, drift or approval/permission requirements stop merging. When native checks/reviews and the verdict pass and branch protection permits, merge through the PR with the expected reviewed head and delete the remote feature branch. Never change protections or approve a deployment.
5. Find the `Main` run on the exact merge SHA. A change to `.github/sdk-version` calls `Release`. Monitor validation, Quality, CLI smoke, trusted E2E, the separate full settings verifier and publication. Its dedicated environment credential must never enter candidate jobs or publication. If setup is missing, verification fails, an environment requests approval or its restrictions change, stop and report the run URL and affected setting. Never change protections or approve a deployment as part of an update.
6. Confirm the completed run created the expected immutable tag from the merged `main` commit. Never create or move a local tag, push `main` directly, bypass a failed gate, or publish by another path.

The bundled updater remains deliberately non-publishing because generation may require handwritten compatibility work. The skill performs Git and pull-request operations only after reviewing the result. GitHub Actions alone creates and pushes the release tag. Manual Release dispatch requires the exact failed candidate SHA for an unchanged retry, or the exact reviewed corrective merge SHA after fixing a failed release. Retain the unpublished SDK version for a correction. The workflow still derives the SDK tag from the selected protected-main commit rather than accepting a tag input, and reruns every release gate.

If there is no generated or handwritten change, do not create a branch, commit, pull request, or release. If unrelated dirty files, an ambiguous SDK version, missing GitHub permissions, failed checks, or required review block the handoff, stop at that boundary and report the exact recovery action.
