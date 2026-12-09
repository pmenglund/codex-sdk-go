---
name: update-codex-protocol
description: Update codex-sdk-go from the latest stable upstream openai/codex Rust release, review compatibility, prove deterministic generation, run the complete local gate, and carry the reviewed change through a protected pull request to GitHub's automated E2E and publication. Use for protocol refreshes or when preparing a new codex-sdk-go release from an upstream rust-vMAJOR.MINOR.PATCH tag.
---

# Update Codex Protocol

## Local update

Use this skill only from the `codex-sdk-go` repository root.

1. Inspect `git status --short --branch`, the active ExecPlan, and remote state. Preserve unrelated changes. For a new update, require clean `main` at `origin/main`, then create `codex/update-protocol-vMAJOR.MINOR.PATCH` before generation. If the invocation continues a reviewed dirty update, keep its files and create the branch before staging.
2. Treat `.envrc` as sensitive. Do not source or print it. The bundled script reads only `CODEX_REPO_ROOT` when the variable is absent.
3. Run `.codex/skills/update-codex-protocol/scripts/update_codex_protocol.sh`. Use `--allow-dirty` only after classifying every existing dirty path as part of this update.
4. Inspect the complete unstaged diff. Generated files under `protocol/` and `rpc/` must name the selected upstream commit. Review changed union and opaque-interface inventories before approving their digests.
5. Follow [SDK migrations](#sdk-migrations) for every public compatibility change. Update handwritten SDK adapters, tests, documentation, CLI metadata, and the release ExecPlan. Rerun the updater until its deterministic generation and complete local gate pass.
6. When the protocol version changes, move the previous `## Updating to protocol …` section from `README.md` to the top of the release history in `UPGRADING.md`. Preserve its examples and keep the history newest first. Leave only the new upgrade step and a link to `UPGRADING.md` in the README's upgrade section. Update the CLI requirement and the link back to the latest step in `UPGRADING.md`. On a rerun, edit the existing step in place. Verify each version appears once and both links resolve.
7. Choose the next SDK version and write it without a `v` prefix to `.github/sdk-version`. Default to the generated Codex version only when that version is greater than the latest immutable SDK tag; otherwise choose a higher semantic version justified by the API change and record the decision. Run `.github/scripts/sdk-release-tag.sh` and `.github/scripts/validate-release-tag.sh "$(.github/scripts/sdk-release-tag.sh)"`.
8. Assign every pending migration, including earlier backfills, to the selected SDK tag. Regenerate the guide with `go run ./internal/migrations -write`, then run `go run ./internal/migrations -check -base origin/main -release` and the complete local gate on the final candidate. Preserve published dates on reruns.

The script lists tags from `https://github.com/openai/codex.git`, chooses the highest tag matching exactly `rust-vMAJOR.MINOR.PATCH`, verifies the fetched commit against the advertised commit, and checks out that commit. It prints the tag and commit before generation, clears inherited `CODEX_REPO_REF` for both generation passes, and rejects non-deterministic output, including changes to newly created untracked generated files. It then runs formatting, the offline updater source fixture, vet, unit tests, race tests, Staticcheck v0.8.1, govulncheck v1.3.0, and `git diff --check`. The analyzers run through pinned `go run ...@version` commands; no separately installed analyzer binaries are required.

If generation reports a changed union inventory, rerun the same generation with
`CODEX_PRINT_UNION_INVENTORY=1`. Review the sorted per-schema hashes and JSON for
every added or changed `oneOf`/`anyOf`. Add typed generation or an explicit opaque
decision as needed, record the decision in the active ExecPlan, and only then
replace `approvedUnionInventorySHA256` with the reported aggregate digest.

Use `--allow-dirty` only after reviewing existing changes. The option does not stage or include files automatically; it only permits the quality run to proceed.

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
4. Watch the required pull-request checks. Fix failures on the branch. When checks pass and branch protection permits, merge through the pull request and delete the remote feature branch. If a reviewer is required, leave the pull request pending for that review rather than bypassing it.
5. The merge of `.github/sdk-version` starts `.github/workflows/release.yml`. Find that run and report its URL. Monitor validation, Quality, E2E, and publication through completion. The happy path requires no human approval: keep both `e2e` and `release` restricted to protected branches with no required reviewers. If an environment requests approval, restore this configured policy while preserving other protections; do not approve the pending job on the user's behalf. Fix failed checks within the authorized scope; report any blocker requiring user input.
6. Confirm the completed run created the expected immutable tag from the merged `main` commit. Never create or move a local tag, push `main` directly, bypass a failed gate, or publish by another path.

The bundled updater remains deliberately non-publishing because generation may require handwritten compatibility work. The skill performs Git and pull-request operations only after reviewing the result. GitHub Actions alone creates and pushes the release tag. Manual Release dispatch requires the exact failed candidate SHA for an unchanged retry, or the exact reviewed corrective merge SHA after fixing a failed release. Retain the unpublished SDK version for a correction. The workflow still derives the SDK tag from the selected protected-main commit rather than accepting a tag input, and reruns every release gate.

If there is no generated or handwritten change, do not create a branch, commit, pull request, or release. If unrelated dirty files, an ambiguous SDK version, missing GitHub permissions, failed checks, or required review block the handoff, stop at that boundary and report the exact recovery action.
