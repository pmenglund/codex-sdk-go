# Workflow and Process Guidelines (Linear)

This document describes our development workflow, from task planning to coding, testing, and deployment. It also outlines how **ExecPlans** tie into our tracking system (Linear) to ensure every significant effort is planned and documented.

## Tracker and Task Management

For `update-codex-protocol` runs, the release ExecPlan in `plans/update-codex-protocol-rust-vMAJOR.MINOR.PATCH.md` is the tracker. Use its path in the Tracker Mapping section and link the plan in the pull request. Skip all Linear steps and issue ID requirements throughout this workflow unless the user explicitly requests Linear tracking. A check that finds no update needs no plan or issue. Complete the local implementation record before merge. Link the planned [annotated tag reference](https://api.github.com/repos/pmenglund/codex-sdk-go/git/ref/tags/v0.177.3) using the candidate SDK version. GitHub Actions records publication in the tag annotation and run summary. Verify it after merge without opening a second PR to edit the plan.

- **Tracker System:** All other work requires a Linear issue.
    - Minor changes and bug fixes are usually individual issues (e.g., “Bug: fix login error”).
    - Large features or epics are tracked as **projects** or **initiatives** with multiple issues or stories.
- **Project vs Issue:** A *project/initiative* represents a large feature or project (spanning multiple days or involving multiple subtasks). An *issue* (story/task/bug) is a single unit of work (often a part of a project). By default, we create **one ExecPlan per project/initiative** to coordinate all its issues.
- **Mapping to ExecPlans:** When you start work on a project/initiative (or any task deemed complex enough), you should either locate the existing ExecPlan for it or create a new one. The ExecPlan lives in `plans/` and should list all relevant issues:
    - The ExecPlan should reference the project/initiative ID and each child issue ID (e.g., LIN-1234).
    - Every planned step in the ExecPlan should correspond to a Linear issue that is tracked. Conversely, every Linear issue under that project/initiative should be reflected in the ExecPlan’s **Progress** or **Plan** section. This one-to-one mapping ensures no work is done off the books.

**When is an ExecPlan required?** – Use an ExecPlan for any work that:
- Is a **project/initiative** in Linear (default rule: 1 ExecPlan per project/initiative).
- Involves a **significant refactor** or architectural change affecting multiple components.
- Introduces uncertainty or research (spiking on a solution, multiple unknowns).
- Will take more than a day or two of effort, or requires multiple PRs to complete.
- *Optional:* For smaller issues, an ExecPlan is usually not needed. However, if the agent or developer feels a plan would help (e.g. the task is tricky or the solution space is unclear), they can create a lightweight ExecPlan or checklist even if not a project.

If a task is **not** complex (straightforward bug fix or minor tweak), you may proceed without an ExecPlan, but still follow coding and testing guidelines. Use judgment: *“When in doubt, make a plan.”* It’s better to have an ExecPlan that turns out simple than to dive in and get lost.

## Linear MCP Server Usage

Use the **Linear MCP server** to fetch, verify, and update issue context throughout the workflow:

- **Lookup:** Pull the Linear issue details (title, description, status, assignee, project) at the start of work so the plan is grounded in the source of truth.
- **Relationship mapping:** Confirm the parent project/initiative and list all child issues when building or updating an ExecPlan.
- **Status updates:** Move issues through states (e.g., Backlog → In Progress → Done) as work progresses.
- **Notes and links:** Attach relevant commit/PR links or notes to the Linear issue when appropriate.

If Linear MCP is unavailable, proceed using the best available context and note the gap in the ExecPlan or PR description.

## Planning & Execution Flow

1. **Pick up a Task:** The AI agent should start by identifying the Linear issue it’s working on (usually provided in the prompt or context by the user). Verify whether it is part of a project/initiative.
2. **Ensure Context:** If it’s a project/initiative or complex task, check if an ExecPlan exists in `plans/`.
    - If yes, open it and review the plan and progress.
    - If no and the task meets the ExecPlan criteria, **create a new ExecPlan** file (see PLANS.md for the template and required sections). Name it clearly (e.g., `plans/LIN-<PROJECT-ID>.md` or a descriptive slug). Populate it following the standard and include references to all child issues (use Linear MCP to list them).
3. **Plan Approval:** (If in team setting) Optionally, get the ExecPlan reviewed by a lead or the user before coding. In AI’s case, it may proceed autonomously but should have high confidence in the plan (or get user confirmation if unsure).
4. **Implement in Steps:** With or without an ExecPlan, the agent should break work into small steps:
    - If using ExecPlan: follow the “Plan of Work” and “Concrete Steps” in the plan. Update the **Progress** checklist as each sub-task is completed. Mark tasks done (with timestamp) in both the plan and in Linear (move issue to Done or attach commit messages).
    - If no ExecPlan (small task): the agent should still outline the solution approach briefly (either mentally or by a short comment) and proceed in logical increments (similar to plan steps).
5. **Frequent Commits:** Commit after each meaningful step or sub-task:
    - Include the Linear issue ID in commit messages (e.g., “LIN-456: add null check” or “Fix input validation (LIN-456)”). This auto-links commits to issues.
    - Ensure each commit compiles and passes tests (see Quality and Testing below).
    - If a step involves a design decision (e.g., choosing one library over another), note it in the ExecPlan’s Decision Log as well as possibly in the commit message.
6. **Testing Each Step:** Run tests locally after each major code change. Don’t wait until the end to test – catch issues early. If adding a new feature, ideally write tests **before** or alongside the code for that feature (as per TDD guidance).
7. **Progress Updates:** Keep Linear updated:
    - Move issues to In Progress / Done as appropriate.
    - If working with an ExecPlan, sync its Progress section with reality. For example, when a sub-task is completed, mark it `[x]` with a timestamp and perhaps add a brief note if needed.
    - If you discover new tasks during implementation (scope changes or additional bugs), add them to Linear and to the ExecPlan (in Progress or as new planned steps), so nothing falls through the cracks.

## Quality Gates (Validation & Success Criteria)

The required `Quality` workflow is secretless and runs on pull requests and through `Main` with stable check names `Go 1.26` and `Go 1.27`, backed by pinned
toolchains 1.26.12 and 1.27.5. It checks formatting,
the checksum-verifying Codex installer fixtures, vet, unit tests, race tests,
Staticcheck v0.8.1, and govulncheck v1.3.0. The Go 1.26 job also records an
atomic coverage profile; a separate least-privilege job publishes it to
Codecov with GitHub OIDC. `codecov.yml` gates project and patch coverage at 80
percent while excluding generated files, executable examples, and credentialed
test support. The workflow must be safe for fork pull requests: it receives no
API credential and does not download or execute Codex.

Staticcheck v0.8.1 builds and analyzes the complete SDK with Go 1.26.12 in both
matrix jobs because it cannot decode Go 1.27 export-data version 5. Vet,
unit/race tests, and govulncheck use each matrix job's native toolchain.

The `Go fuzz tests` workflow runs every night at 03:17 UTC and supports manual
dispatch. It fuzzes RPC message parsing, line framing, protocol decoding, turn
notifications, pagination cursors, and schema unions for 60 seconds each. A
failed job uploads the Go fuzz log and any saved inputs.
To reproduce a saved input, place it under the package's `testdata/fuzz/<target>/`
directory and run `go test -run '^<target>/<input>$' ./<package>`. Commit the
minimized input alongside the fix so regular tests exercise it.

`Main` compares the entire push range. For ordinary merges it calls Quality and
selects smoke tests when relevant. A change to `.github/sdk-version` calls Release,
which owns both jobs for that commit. A manual retry reuses the selected candidate
SHA in every job. This keeps one Quality matrix and one CLI check per release.

The `Pinned CLI smoke tests` workflow runs for every release and on protected-main pushes that change Go
code, dependencies, or the pinned CLI setup. It installs the verified CLI, exports
its production schemas, compares the complete tree digest and reproduces all
generated files. It checks manual structures and unions, then exercises
cancellation, archive and summary results with a local model provider. Release
requires Quality and smoke to pass before credentialed tests and publication.

The `Trusted E2E` workflow runs by manual dispatch or as the reusable release
gate. Its `e2e` GitHub Environment must allow protected branches without
required reviewers, and the reusable caller must provide `OPENAI_API_KEY`. The
workflow installs the exact Codex release recorded in `.github/codex/version`, verifies the archive against
`.github/codex/checksums.txt`, then scopes the API key to the single step that
constructs `CODEX_E2E_LOGIN_PARAMS_JSON` and runs
`go test -tags=e2e ./test/e2e`.

`.github/sdk-version` is the authoritative SDK release version and is separate
from the pinned Codex CLI version. A protected `main` merge that changes this
file automatically invokes `Release` from `Main`. Manual dispatch must name the exact failed
candidate for an unchanged retry or the exact merged corrective commit after
fixing a failed release. The workflow derives the tag from that commit, passes reusable
Quality and CLI checks, then runs trusted E2E before publishing. The coverage
job waits up to six minutes for successful Codecov project and patch results on
the exact candidate. It accepts checks from the Codecov app and statuses from
its bot. A missing, conflicting or failing verdict blocks publication.
The publish job has only `contents: write`, refuses conflicting or non-increasing
tags, requires at least v0.145.0 for the typed-union migration and pushes only
the new annotated tag.

The local updater script must never stage, commit, tag, or push. The
`update-codex-protocol` skill may stage reviewed paths by name, commit and push
a feature branch, open and merge a protected pull request, and monitor the
automatic Release run. It must never push `main` directly or create a tag.

Repository settings must require `Go 1.26`, `Go 1.27` and `Coverage report`
from GitHub Actions and both `codecov/project` and `codecov/patch` from Codecov on
`main`. A successful upload alone does not establish the 80% coverage targets.
Keep strict PR checks, administrator enforcement, and protection against force
pushes and release tag deletion or rewriting. Both `e2e` and `release` must allow deployments only
from protected branches and have no required reviewers. Successful validation,
Quality, E2E, and publication proceed automatically; failed checks block release.
Request the full settings check through the trusted-main Actions verifier before
preparing and immediately before merging a release. Follow
`docs/trusted-release-settings.md`: run the requester copied from `origin/main`
outside the candidate checkout and bind the fresh verdict to the exact reviewed
PR head and current main/base. A main-attached dispatch run is not a native
head-SHA check. The verifier retains `verify-release-settings.sh` for branch
protection, exact check/App pairs, tag rules including bypass actors, and both
environments. Its credential/attestation design remains blocked: a ruleset GET
can omit `bypass_actors`, and the earlier Administration-read token recipe has
been withdrawn. Omission is unavailable evidence, explicit empty is only a
bypass-list pass, and nonempty is drift. Do not provision a token, add write
scope, or equate branch/public tag reads with full attestation. The proposed
`settings-verification` environment is an isolation boundary, not a solution
to visibility. The authenticated context-job environment read receives explicit
Actions read through only `Main.release`, `Release.settings`, and
`Release settings.context`. Missing complete evidence, access, successful fresh
verdicts, changed refs, or drift stops the run.
After E2E, a separate trusted verifier job gates publication with the same full
check and exact candidate/base outputs. Publication also rechecks visible tag
rules immediately before pushing with its ordinary Actions token, which can
lack access to bypass actors and branch protection. That public subset never
replaces the full check. No extra credential enters candidate jobs or publishing.
If settings drift or a job requests approval, stop and report the
setting and run URL. Leave protection settings and pending approvals to the
maintainer. Never push directly to resolve a blocked release.

The publication job records the gated SHA, Codex commit, stable schema digest
and Actions URL in the immutable tag. Read it with `git tag -l --format='%(contents)' vX.Y.Z`
after fetching tags. Follow the tag reference's `object.url` for the same evidence
via the API. The job summary also records the verified remote object and commit.
An unchanged retry verifies the complete annotation against the gated commit
and preserves the original publication run URL. Conflicting evidence stops the
retry without changing the existing tag.

If a bad Go module version is published, never move its tag. Tell consumers to
pin the prior good version, add a `retract` directive in the next corrective
release when appropriate, publish a higher immutable tag, and communicate the
replacement version in release notes.

- **Code Review:** Open a Pull Request (PR) for the changes. The PR should ideally be tied to the project/initiative or parent issue. In the PR description:
    - Summarize what the change accomplishes and **how to test it** (if not obvious).
    - If an ExecPlan was used, mention it (e.g., “Implemented according to plan in `plans/LIN-1234.md`”) and ensure all plan items are completed.
    - List the Linear issues addressed by this PR (e.g., “Closes LIN-456, LIN-457”).
    - If not all issues of the project are done (e.g., splitting into multiple PRs), note what remains and that the plan will continue.
- **Continuous Integration (CI):** Our CI pipeline runs automatically on each PR:
    - Code formatting and lint checks (must pass).
    - All unit and integration tests (must pass).
    - (If applicable) Security or type checks, etc.
    - The agent should ensure these all pass *before* marking a PR ready. It can run the same commands locally (see below).
- **Manual QA (if any):** For certain features, a team member might do a manual test in a staging environment. The ExecPlan’s **Validation** section (and APP.md’s instructions) should outline how to run the app and what to verify. The agent should have already validated the acceptance criteria as per the plan.

**Definition of Done:** A task/feature is considered done when:
- Its code is written and meets all acceptance criteria (as per tests and validation steps).
- All **mandatory tests** are written and passing.
- Documentation (code comments, relevant markdown docs) is updated.
- The ExecPlan (if one was used) is fully updated – Progress 100%, Decision Log complete, Outcomes written.
- The change is merged into the main branch (after code review approval).
- The Linear issue(s) are closed/resolved.

## Branching and Release Workflow

*(Adjust this section to your Git branching model.)* For example:
- We follow a simple model: feature work is done in feature branches named after the task (e.g., `feat/LIN-1234-user-profile`). The agent can create a branch when starting on a project or issue.
- Once work is done (or at a good stopping point), open a PR from that branch to `main` (or `develop` if using Git Flow).
- Multiple PRs can reference the same ExecPlan/project if we deliver in increments; ensure the ExecPlan covers the full project and is updated as each PR completes part of it.
- Releases are cut from `main` periodically. Ensure that all merged code has associated closed issues and (if applicable) completed ExecPlans.

## Automation & Compliance

To enforce this workflow:
- We use **branch protection and CI** to block merging if checks fail or if PR lacks linked issues.
- Optionally, a bot or script may verify that for any PR referencing a project, a corresponding ExecPlan file exists in `plans/`. (E.g., if PR title has LIN-1234, ensure `plans/LIN-1234.md` is in the diff or already in repo.) This catches if someone forgot to make a plan.
- We might introduce a checklist in PR templates reminding contributors (and the AI) to follow these steps (e.g., “- [ ] Tests passing, - [ ] ExecPlan updated, - [ ] Issue linked”).
- The AI assistant is expected to self-check compliance: after finishing, it should confirm to the user that all process steps were followed (or flag if something like an ExecPlan was skipped).

By adhering to this WORKFLOW, we ensure that AI-assisted development is transparent and trackable. Every feature has a paper trail (via Linear and ExecPlans), and nothing significant happens without oversight. This maintains **accountability** and prevents “rogue” changes outside the planning process.
