# Trusted release settings verification

The Cloud integration cannot read branch protection. The draft `Release settings`
workflow is designed to verify on protected `main`, using only code from that exact main
commit. It never checks out a PR head, installs candidate dependencies, runs
candidate scripts, uploads artifacts, or passes its separate read credential to
tests or publication. `verify-release-settings.sh` remains the full policy check.
Its `--public-tag-rules` mode is only the additional immediate publication check;
it cannot satisfy a full verdict.

## Blocked attestation design

This infrastructure patch does not create or change any GitHub setting or
credential. Until the attestation design and live acceptance are resolved, leave its PR draft and
unmerged. The Codex 0.178.0 update remains stopped.

The earlier Administration-read token recipe is withdrawn. GitHub's
[Get a repository ruleset](https://docs.github.com/en/rest/repos/rules#get-a-repository-ruleset)
supports reading endpoint data with Metadata read or Rulesets read, but separately
states that `bypass_actors` is returned only when the caller has write access to
the ruleset. A successful endpoint read, branch-protection read, or public tag
rule read therefore does not establish complete bypass visibility. Administration
read is documented for branch protection; it has not been proven to provide
the bypass evidence needed here.

The full checker treats an omitted `bypass_actors` property as unavailable evidence
and stops with classification 3. An explicit empty array passes only the bypass
portion of the check; all other policy checks still apply. A nonempty array is
policy drift (classification 5). Null or another non-array value is invalid
evidence (classification 4). The publication-only `--public-tag-rules` subset may
check visible rules when the property is absent, but it never supplies full
attestation. No list is supplied from static configuration or a default value.

No genuinely least-privilege complete bypass-attestation path has been verified
in this task. `SETTINGS_READ_TOKEN` is an inert draft placeholder, not an approved
credential recipe. Do not create a token, add write scope, broaden Actions or
Cloud credentials, or create/change an environment to make this draft pass.
The design remains blocked. Any external attestation mechanism or credential
change needs separate authorization and review, including its freshness,
provenance, and exact head/base binding. No unverified alternative is offered.

The proposed `settings-verification` environment would isolate any separately
authorized future verifier credential. The code requires protected-branch-only
policy, no custom branch patterns or approval/timer rules, plus protected main,
the expected repository, trusted checkout SHA, and an approved caller workflow.
That boundary does not solve the bypass-visibility problem. No environment or
credential is provisioned by this patch; do not dispatch the draft. GitHub can
create environments referenced by workflows.

The context job deliberately uses an authenticated environment GET. Its ordinary
Actions token has explicit `actions: read` and `contents: read`. The reusable
caller chain explicitly permits Actions read only at `Main.release`,
`Release.settings`, and `Release settings.context`; other jobs keep their
existing restrictions. Reusable workflows cannot escalate beyond caller grants.
There is no anonymous fallback and no assumption that public availability makes
an authenticated call authorized. GitHub's
[environment endpoint documentation](https://docs.github.com/en/rest/deployments/environments#get-an-environment)
lists Actions read for fine-grained authenticated calls and separately permits
anonymous public-resource reads. Fixtures verify wiring and denial behavior,
not hosted access.

No `secrets: inherit` is used. The placeholder is referenced only by the trusted
producer step; it does not enter candidate tests, artifacts, logs, Cloud or the
publish job. Publication keeps only its ordinary Actions token. Missing or
insufficient evidence fails closed. Do not print tokens, enable shell tracing,
or relax policy to diagnose a failure.

Cloud needs its existing repository access plus Actions read/write to dispatch
and inspect this workflow and PR read access to bind context. This patch expands
no Cloud permission. If dispatch is unavailable, stop and report it. A maintainer
may dispatch the exact request on main and provide its run ID to `verify` below;
that still needs the unique request identifier and exact reviewed head/base.

## Dormant operator entry points

These commands document the candidate interface after a separately authorized
design decision and live acceptance. Do not use them to resume release work or
dispatch the draft while complete bypass attestation remains unresolved.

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

The bypass-attestation design must first be resolved without an assumed read-only
token capability. Separately authorized setup and trusted-main bootstrap would
then be needed. The workflow must exist on trusted main before a main dispatch can run it. A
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
