# Trusted release settings verification

The Cloud integration cannot read branch protection. Full verification runs in
`Release settings` on protected `main`, using only code from that exact main
commit. It never checks out a PR head, installs candidate dependencies, runs
candidate scripts, uploads artifacts, or passes its separate read credential to
tests or publication. `verify-release-settings.sh` remains the full policy check.
Its `--public-tag-rules` mode is only the additional immediate publication check;
it cannot satisfy a full verdict.

## Pending maintainer setup

This infrastructure patch does not create or change any GitHub setting or
credential. Until setup and live acceptance are complete, leave its PR draft and
unmerged. The Codex 0.178.0 update remains stopped.

A maintainer must separately establish a dedicated GitHub environment named
`settings-verification`, restricted to protected branches with no custom branch
patterns and no reviewer, timer, or other protection-rule types. The verifier
also requires protected `refs/heads/main`, the expected repository, trusted
checkout SHA, and the approved caller workflow. Its context job and requester
reject an absent or drifted environment before verification. Do not dispatch
until this environment has been explicitly provisioned and reviewed; GitHub can
otherwise create environments referenced by workflows.

Put `SETTINGS_READ_TOKEN` **only in this environment**, never in repository or
organization secrets, `release`, `e2e`, Cloud variables, or a candidate checkout.
Use an expiring fine-grained token limited to `pmenglund/codex-sdk-go` with
Administration: read, Actions: read, Contents: read, Pull requests: read, and
Metadata: read.
Administration read is needed for branch protection and complete ruleset bypass
visibility; Actions read covers environment policy reads, and other reads bind
main, PRs, and release ancestry. No write, approvals, secrets, workflow-write, or organization
permissions are needed by this credential. A repository-scoped read-only GitHub
App credential with equivalent access is an alternative, but issuance/renewal
must preserve this trusted-job boundary. This patch creates neither an App nor
a token broker.

The ordinary Actions token handles trusted checkout and the public environment
read; it is never assumed to have Administration read. The separate credential
is exposed only to the trusted producer step. No `secrets: inherit` is used.
Publication keeps only its ordinary Actions token. Missing, expired,
insufficient, or inaccessible credentials fail closed. Do not print tokens,
enable shell tracing, add untrusted actions, or relax environment policy to
diagnose a failure.

Cloud needs its existing repository access plus Actions read/write to dispatch
and inspect this workflow and PR read access to bind context. This patch expands
no Cloud permission. If dispatch is unavailable, stop and report it. A maintainer
may dispatch the exact request on main and provide its run ID to `verify` below;
that still needs the unique request identifier and exact reviewed head/base.

## Request a full verdict

Always run the requester from trusted main code, including before merge. After
fetching, copy the single helper out of main to a temporary directory outside the
candidate checkout. No candidate script is needed for these requests.

```bash
git fetch origin main --tags
settings_tmp="$(mktemp -d)"
git show origin/main:.github/scripts/trusted-release-settings.py > "$settings_tmp/settings.py"
python3 "$settings_tmp/settings.py" request
```

That command verifies main before preparation. It dispatches
`release-settings.yml` on main and waits up to ten minutes. Before automated
merge, re-fetch main, copy the helper again, and use the exact reviewed PR head
and base (replace variables with the reviewed values):

```bash
python3 "$settings_tmp/settings.py" request --pr "$pr" --head "$reviewed_head" --base "$reviewed_base"
```

The response records the run URL, request identifier, PR number, head and base.
Merge only the reviewed head after native checks and reviews also pass. Never
interpret a settings run as a native head-SHA check or add it to branch protection
without a separate design review. Revalidate an existing exact request using:

```bash
python3 "$settings_tmp/settings.py" verify "$run_id" --pr "$pr" --head "$reviewed_head" --base "$reviewed_base" --request-id "$request_id"
```

Dispatch runs attach to main, not the PR head. The trusted workflow's run name
binds the unique request, PR, head and base. The consumer reads GitHub run
metadata and requires the expected repository IDs/names, active workflow ID and
path, dispatch event, main branch, exact base SHA, exact request name, completed
success, and creation/start/update times no older than ten minutes. It reads
current main and PR refs again after success. Wrong, missing, stale, failed,
future-dated or ambiguous evidence blocks the operation. A head/base change
requires a new request. An arbitrary green check cannot substitute for this
evidence. GitHub has no atomic transaction combining a settings read and a merge:
the final read happens immediately before the helper returns, and native strict
protections plus an expected-head merge remain the server-side safeguards.

## Publication

After Quality, smoke and credentialed E2E, Release calls the verifier as an
isolated job. It checks out the caller's trusted protected-main workflow SHA,
never `candidate_sha`, confirms the candidate is an ancestor of exact current
main, runs the full policy check and reads refs again. Publication depends on
that job and checks its exact candidate/base outputs and ten-minute timestamp
against current main before reaching tag creation. A moved base or long
environment wait requires a new full run; use the existing exact-candidate
Release retry procedure. Tag creation, annotation and immutable remote-object
verification are unchanged.

## Acceptance and bootstrap hold

Run `bash .github/scripts/test-trusted-release-settings.sh` and the existing
release-settings fixture for offline success and denial/drift/identity/age/ref
movement cases. Fake-CLI fixtures do not establish live access.

The workflow must exist on trusted main before a main dispatch can run it. A
feature-branch dispatch is rejected and is not an acceptable pilot. Resolving
this bootstrap step needs a separate maintainer decision; do not merge this
draft or relax the gate to manufacture live evidence. Live acceptance must
demonstrate scoped credentials, the full settings read, exact PR/base binding,
native check attachment, a deliberate negative case without changing production
protections, and publication dependency behavior. No live setup or successful
new verdict is claimed by this patch.

References: [dispatch identity](https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows#workflow_dispatch),
[reusable caller context](https://docs.github.com/en/actions/reference/workflows-and-actions/reusing-workflow-configurations#github-context),
[branch-protection read permissions](https://docs.github.com/en/rest/branches/branch-protection#get-branch-protection),
and [workflow-run metadata](https://docs.github.com/en/rest/actions/workflow-runs#get-a-workflow-run).
