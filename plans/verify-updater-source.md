# Verify the Codex source used by protocol updates

This ExecPlan is a living document maintained under `PLANS.md` at the repository root. Update its progress, discoveries, decisions, and outcomes as implementation proceeds.

## Purpose / Big Picture

An SDK maintainer running `.codex/skills/update-codex-protocol/scripts/update_codex_protocol.sh` should generate from the newest stable tag advertised by the upstream `openai/codex` repository. The updater should print that tag and the exact commit it checked out before running Cargo, the Rust build tool. An unrelated local tag or inherited `CODEX_REPO_REF` must not change the generated source. Offline fixtures will demonstrate these behaviors without building Codex.

## Tracker Mapping

`WORKFLOW.md` governs this work. Linear issue COLIN-234 tracks the implementation and is the parent task for this plan. The Progress entries in `plans/verify-updater-source.md` track its offline regression fixture, verified source selection, generation environment, and pull request delivery. No separate child issues are needed for this single pull request.

## Progress

- [x] (2026-12-06 04:54Z) Inspected the updater, generator override, current shell fixture conventions, and quality workflow.
- [x] (2026-12-06 05:55Z) Created Linear issue COLIN-234 for the updater fix.
- [x] (2026-12-06 05:57Z) Extracted the current functions and ran the new fixture before changing them. It failed on both the local-only higher tag and inherited `CODEX_REPO_REF`.
- [x] (2026-12-06 05:58Z) Selected a stable upstream tag, compared its advertised and fetched commits, and used the verified commit for the temporary worktree.
- [x] (2026-12-06 05:58Z) Cleared `CODEX_REPO_REF` for both generation passes and passed the offline fixture, including tag movement and remote error cases.
- [x] (2026-12-06 06:03Z) Passed the offline fixture, all existing shell fixtures, `go test ./...`, `go test -race ./...`, vet, Staticcheck, govulncheck, actionlint, Bash syntax checks, and `git diff --check`.
- [x] (2026-12-06 06:05Z) Reviewed and committed the complete diff, opened protected PR #39, linked it to COLIN-234, and confirmed Quality passed on Go 1.26, Go 1.27, and coverage.

## Surprises & Discoveries

The updater currently runs `git fetch --tags --force` and then selects from `git tag --list`. That list includes tags created only in the local Codex checkout. It adds its temporary worktree from the selected tag name. `internal/codegen/main.go` reads `CODEX_REPO_REF` and creates another worktree when that variable is set. The updater sets `CODEX_REPO_ROOT` for `go generate` but leaves `CODEX_REPO_REF` in the environment, so the generator can choose a different source. The two deterministic generation passes can agree with each other while both use that unintended source.

The first fixture run against extracted old behavior failed on both regressions. It selected local-only `rust-v9.9.9` while the fixture upstream advertised `rust-v1.3.0`; the fake `go` process saw `CODEX_REPO_REF=rust-v9.9.9` on both calls. With the fix, the fixture selects the advertised annotated tag, then verifies a newer lightweight tag, and passes the moved-tag, no-stable-tag, and unreachable-remote checks.

## Decision Log

- Decision. Use the fixed upstream URL `https://github.com/openai/codex.git` to discover and fetch release tags during this updater workflow. The local Codex checkout supplies Git object storage and the temporary worktree. This makes the source independent of local tags and remote configuration. Date and author. 2026-12-06, Codex.
- Decision. Resolve the tag to a commit identifier before creating the worktree, and compare the fetched commit with the commit advertised by the upstream tag listing. A tag is a named pointer that can move. The commit identifier is the exact source used by both generation passes. Date and author. 2026-12-06, Codex.
- Decision. Clear `CODEX_REPO_REF` only in each `go generate` child process by using `env -u CODEX_REPO_REF`. The generator already uses `CODEX_REPO_ROOT` when that ref is absent. Date and author. 2026-12-06, Codex.
- Decision. Put source selection and the generation command in a small shell library that the updater sources. The fixture can call selection with a disposable local Git remote and generation with a fake `go` executable. The updater passes the fixed upstream URL. Date and author. 2026-12-06, Codex.

## Outcomes & Retrospective

The source selection and generation environment changes are implemented in [PR #39](https://github.com/pmenglund/codex-sdk-go/pull/39). The offline fixture and local quality gates pass, and GitHub Quality passed on Go 1.26, Go 1.27, and coverage. The updater now prints the selected tag and verified commit before generation; generation runs from that worktree with the inherited ref removed. The PR awaits the repository's normal review and merge process.

## Context and Orientation

`.codex/skills/update-codex-protocol/scripts/update_codex_protocol.sh` locates a Codex Git checkout using `CODEX_REPO_ROOT`, chooses a Rust release tag, creates a temporary Git worktree, invokes `go generate ./...` twice, and runs quality checks. A worktree is a separate checkout sharing the same Git object database. `gen.go` runs `go run ./internal/codegen`. `internal/codegen/main.go`, through `codexSourceForGeneration`, can replace the checkout named by `CODEX_REPO_ROOT` when `CODEX_REPO_REF` is set. `.github/workflows/tests.yml` runs the repository's existing shell fixture scripts. The new fixture should follow the disposable Git repository pattern in `.github/scripts/test-content-manifest.sh`.

## Plan of Work

The first milestone is an offline failing reproduction. Extract the updater's current tag selection and `generate` command into `.github/scripts/codex-updater-source.sh` without changing their behavior. Source that library from the updater, then add `.github/scripts/test-update-codex-protocol-source.sh`. Create a disposable bare Git repository to act as upstream, tag stable commits there, clone it as the local Codex checkout, and create a higher stable tag only in that local checkout. Write assertions that select the remote's highest stable tag, accept both lightweight and annotated tags, and ignore prerelease or malformed names. Add a case in which `CODEX_REPO_REF` names a conflicting local commit and a fake `go` executable records the environment received by two generation calls. Run the fixture against the extracted old behavior first and record the failures in this plan. The fixture must fail on its source or environment assertions, rather than merely on a missing function or command.

The second milestone is source selection. Change the new library's selection function to take the local checkout, upstream URL, and a unique temporary Git ref as arguments. Read tag names only from `git ls-remote --tags` for that URL, accept exactly `refs/tags/rust-vMAJOR.MINOR.PATCH` with decimal components, and choose the highest version numerically. For an annotated tag, use its peeled `^{}` commit line. For a lightweight tag, use its tag ref commit. Fetch the selected tag from the same URL without importing all remote tags, peel the fetched object to a commit, and require equality with the advertised commit. Create the worktree from that commit identifier, verify its `HEAD` and `codex-rs` directory, and print the selected tag and full commit identifier before Cargo runs. Fail before Cargo if discovery, fetching, comparison, or checkout fails. Install cleanup before creating the temporary ref or worktree so retries leave no updater-owned ref or worktree.

The third milestone isolates generation and closes the regression. Change the library's generation function so both updater calls to `go generate ./...` clear `CODEX_REPO_REF` while setting `CODEX_REPO_ROOT` to the verified worktree. Extend the offline fixture to assert that a conflicting inherited ref is absent from the fake `go` process on both calls and that the worktree still identifies the selected commit. Add the fixture to `.github/workflows/tests.yml` and to the updater's local quality commands. Keep the fixture independent of live GitHub access and Cargo. Review the script's error paths with a tag that moves between listing and fetch, an unreachable remote, and a remote with no stable tag. Each should stop before generating.

## Concrete Steps

From the `codex-sdk-go` repository root, first run the new fixture before changing source selection. It should fail on the local-only higher tag or conflicting ref. After implementing the changes, run the following commands with the Go version selected by `go.mod`.

    bash .github/scripts/test-update-codex-protocol-source.sh
    go test ./internal/codegen
    go test ./...
    go test -race ./...
    go vet ./...
    GOTOOLCHAIN=go1.26.11 go run honnef.co/go/tools/cmd/staticcheck@v0.8.1 ./...
    go run golang.org/x/vuln/cmd/govulncheck@v1.3.0 ./...
    go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.7
    git diff --check

Expect the offline fixture to exit zero and print the selected fixture tag and commit. It should report the same commit in the temporary worktree and an unset `CODEX_REPO_REF` in both generation calls. Quality commands should exit zero. Then inspect the complete diff, open one pull request, and wait for the required Quality checks before requesting review or merging under `WORKFLOW.md`.

## Validation and Acceptance

The local-only `rust-v9.9.9` fixture tag must lose to a lower stable tag advertised by the fixture upstream. Both an annotated upstream tag and a lightweight upstream tag must resolve to the advertised commit. A moved tag must produce a clear mismatch error before any Cargo or generation command. With `CODEX_REPO_REF` set to an unrelated local commit, both fake generation calls must observe it unset and use the verified worktree. After an upstream lookup or fetch failure, the updater must exit nonzero and leave no updater-owned ref or worktree. CI must run the fixture and pass the full repository gates.

## Idempotence and Recovery

The fixture uses temporary Git repositories and removes them with a shell trap. The updater should place its own fetched ref under a unique name, delete only that ref, and remove its own worktree and temporary directory on every exit path. A retry should repeat upstream discovery and comparison rather than trust cached local tag names. If the upstream tag changes between discovery and fetch, stop and rerun the updater after checking the upstream state. Inspect existing dirty SDK files before using the updater's `--allow-dirty` option.

## Artifacts and Notes

The current source path is visible in these excerpts.

    git -C "$codex_root" fetch --tags --force
    git -C "$codex_root" tag --list 'rust-v*' | ... | sort -V | tail -n 1
    git -C "$codex_root" worktree add --detach "$generation_root" "$latest_tag"
    CODEX_REPO_ROOT="$generation_root" go generate ./...

Keep short before-and-after fixture output here during implementation, including the selected tag, verified commit identifier, whether Cargo was reached on failure, and the worktree cleanup result.

    Before: source selection used rust-v9.9.9 instead of upstream rust-v1.3.0
    Before: both fake go calls inherited CODEX_REPO_REF=rust-v9.9.9
    After: updater source fixture passed: rust-v1.3.0 at <fixture commit>

The fixture runs entirely against temporary Git repositories, so the commit identifier changes on each run. Its moved-tag case confirms the fetched ref is deleted after a mismatch. It also runs the production updater on no-stable, unreachable, and moved-tag cases through an offline Git wrapper; each exits before generation or Cargo and leaves no updater-owned ref or worktree. The production updater installs its exit trap before source selection and checks the worktree HEAD before starting generation.

    Local validation: shell fixtures, Go unit and race suites, vet, Staticcheck,
    govulncheck, actionlint, Bash syntax, and git diff --check all passed.
    GitHub Quality: Go 1.26, Go 1.27, and Coverage report passed in run 47616072745.

## Interfaces and Dependencies

Use Bash and Git already required by the updater. Source `.github/scripts/codex-updater-source.sh` from the updater. Define `select_upstream_codex_source` to receive the local checkout, upstream URL, and temporary ref; on success it sets `selected_tag` and `selected_commit` to the stable tag and verified full commit identifier. Define `run_verified_generation` to receive the verified worktree path and run `env -u CODEX_REPO_REF CODEX_REPO_ROOT="<worktree>" go generate ./...`. The selection function must handle Git's annotated and lightweight tag output without executing text from a tag name. The updater passes `https://github.com/openai/codex.git`. The fixture calls selection against a local bare Git remote and calls generation with a fake `go` executable. No new Go module dependency is needed.

## Revision Note

During drafting, the first milestone was changed to extract the current functions before writing their failing fixture. That makes the initial failure demonstrate the actual local-tag and inherited-ref defects instead of a missing test hook. The interfaces now name the two functions so the updater and fixture can call the same code.

During implementation, the fixture added an annotated-tag case followed by a newer lightweight-tag case. This proves both Git tag forms resolve to commits while preserving a clear failing-first check against the local-only tag.

The offline fixture was then extended to invoke the real updater on failure paths through a Git wrapper that redirects only its canonical upstream URL to temporary local remotes. This verifies the script's cleanup and early exit without requiring GitHub or a Codex build.

At handoff, the plan records the protected pull request and the first successful Quality run. This closes the implementation checklist while leaving merge to the repository's review process.
