#!/usr/bin/env bash
set -euo pipefail

# Read-only maintainer preflight and publication check.
api=repos/pmenglund/codex-sdk-go
# GitHub omits bypass actors from the ordinary Actions token. Enforce
# the visible rules again immediately before publication.
gh api "$api/rulesets/20775618" | jq -e --arg mode "${1:-full}" '
  .target=="tag" and .enforcement=="active" and (.bypass_actors==[] or ($mode=="--public-tag-rules" and (has("bypass_actors")|not))) and
  (.conditions.ref_name.include | index("refs/tags/v*") != null) and .conditions.ref_name.exclude==[] and
  ([.rules[].type] | contains(["deletion","non_fast_forward"]))
' >/dev/null || { echo "Check the immutable v* tag ruleset, including exclusions and bypass actors." >&2; exit 1; }
if [[ "${1:-}" == --public-tag-rules ]]; then exit 0; fi

protection="$(gh api "$api/branches/main/protection")"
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
