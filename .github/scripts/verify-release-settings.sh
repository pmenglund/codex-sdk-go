#!/usr/bin/env bash
set -euo pipefail

# GET-only full policy check, plus a separate publication-only subset.
api=repos/pmenglund/codex-sdk-go
mode="${1:-full}"
# Endpoint read permission does not guarantee bypass visibility. GitHub documents
# that bypass_actors is returned only to a caller with write access to the ruleset.
# Do not infer an empty list, add write scope, or treat the public subset as full evidence.
ruleset="$(gh api "$api/rulesets/20775618")" || { echo "Cannot read release tag ruleset; attestation unavailable." >&2; exit 1; }
jq -e 'type=="object"' >/dev/null <<< "$ruleset" || { echo "Invalid release tag ruleset response." >&2; exit 1; }
if ! jq -e 'has("bypass_actors")' >/dev/null <<< "$ruleset"; then
  if [[ "$mode" != --public-tag-rules ]]; then
    echo "Full tag attestation unavailable: bypass_actors was omitted; credential/attestation design remains blocked." >&2
    exit 3
  fi
elif ! jq -e '.bypass_actors | type=="array"' >/dev/null <<< "$ruleset"; then
  echo "Invalid tag attestation: bypass_actors must be an explicit array." >&2
  exit 4
elif ! jq -e '.bypass_actors==[]' >/dev/null <<< "$ruleset"; then
  echo "Tag policy drift: bypass_actors is nonempty." >&2
  exit 5
fi
jq -e '
  .target=="tag" and .enforcement=="active" and
  (.conditions.ref_name.include | index("refs/tags/v*") != null) and .conditions.ref_name.exclude==[] and
  ([.rules[].type] | contains(["deletion","non_fast_forward"]))
' >/dev/null <<< "$ruleset" || { echo "Check the immutable v* tag ruleset and exclusions." >&2; exit 1; }
if [[ "$mode" == --public-tag-rules ]]; then
  echo "Visible tag rules verified; this is not full settings attestation."
  exit 0
fi

protection="$(gh api "$api/branches/main/protection")" || { echo "Cannot read main branch protection; full attestation unavailable." >&2; exit 1; }
jq -e '
  .required_status_checks.strict and .enforce_admins.enabled and
  (.required_pull_request_reviews != null) and .allow_force_pushes.enabled == false
' >/dev/null <<< "$protection" || { echo "Check main PR, strict status, administrator and force-push protections." >&2; exit 1; }

for name in 'Go 1.26' 'Go 1.27' 'Coverage report' codecov/project codecov/patch; do
  app=15368
  if [[ "$name" == codecov/* ]]; then app=254; fi
  jq -e --arg name "$name" --argjson app "$app" \
    'any(.required_status_checks.checks[]; .context==$name and .app_id==$app)' >/dev/null <<< "$protection" ||
    { echo "Missing required main check $name from GitHub App $app." >&2; exit 1; }
done

for env in release e2e; do
  gh api "$api/environments/$env" | jq -e '
    .deployment_branch_policy.protected_branches == true and
    .deployment_branch_policy.custom_branch_policies == false and
    [.protection_rules[].type] == ["branch_policy"]
  ' >/dev/null || { echo "Check $env environment branch restrictions and approval requirements. Stop for maintainer review." >&2; exit 1; }
done
echo "Release settings verified."
