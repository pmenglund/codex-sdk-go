#!/usr/bin/env bash
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
fixture="$(mktemp -d)"
trap 'rm -rf "$fixture"' EXIT
cat > "$fixture/gh" <<'FAKE'
#!/usr/bin/env bash
set -euo pipefail
[[ "$1" == api && "$#" == 2 ]]
case "$2" in
  */branches/main/protection)
    jq -n --arg missing "${MISSING:-}" '{
      required_status_checks:{strict:true,checks:[
        ("Go 1.26","Go 1.27","Coverage report","codecov/project","codecov/patch") |
        select(.!=$missing) | {context:.,app_id:(if startswith("codecov/") then 254 else 15368 end)}]},
      enforce_admins:{enabled:true},allow_force_pushes:{enabled:false},required_pull_request_reviews:{}
    }' | jq "${MUTATE:-.}" ;;
  */environments/*)
    jq -n --arg name "${2##*/}" --arg approval "${APPROVAL:-}" '{
      deployment_branch_policy:{protected_branches:true,custom_branch_policies:false},
      protection_rules:(if $approval==$name then [{type:"required_reviewers"}] else [{type:"branch_policy"}] end)
    }' | jq "${MUTATE:-.}" ;;
  */rulesets/*)
    # Synthetic visibility states; no credential scope is inferred from them.
    jq -n --arg state "${BYPASS_STATE:-omitted}" '{
      target:"tag",enforcement:"active",
      conditions:{ref_name:{include:["refs/tags/v*"],exclude:[]}},
      rules:[{type:"deletion"},{type:"non_fast_forward"}]
    } | if $state=="empty" then .bypass_actors=[]
        elif $state=="nonempty" then .bypass_actors=[{actor_id:1,actor_type:"Integration",bypass_mode:"always"}]
        elif $state=="invalid" then .bypass_actors=null
        elif $state=="omitted" then . else error("invalid fixture bypass state") end' | jq "${MUTATE:-.}" ;;
  *) exit 1 ;;
esac
FAKE
chmod +x "$fixture/gh"
export PATH="$fixture:$PATH"
verify=.github/scripts/verify-release-settings.sh
# Explicit empty evidence is a fabricated full response, not proof of read-token access.
export BYPASS_STATE=empty
"$verify"
for drift in MISSING=codecov/patch MISSING=codecov/project APPROVAL=e2e APPROVAL=release; do
  if env "$drift" "$verify" >/dev/null 2>&1; then
    echo "accepted $drift" >&2
    exit 1
  fi
done

for state in omitted nonempty invalid; do
  case "$state" in
    omitted) expected=3; message='bypass_actors was omitted' ;;
    nonempty) expected=5; message='bypass_actors is nonempty' ;;
    invalid) expected=4; message='bypass_actors must be an explicit array' ;;
  esac
  if output="$(BYPASS_STATE="$state" "$verify" 2>&1)"; then
    echo "accepted full-mode bypass state $state" >&2
    exit 1
  else
    [[ "$?" == "$expected" ]] || { echo "wrong failure classification for $state" >&2; exit 1; }
    [[ "$output" == *"$message"* && "$output" != *'Release settings verified.'* ]]
  fi
done
# The publication-only subset may lack bypass evidence; it never supplies a full verdict.
BYPASS_STATE=omitted "$verify" --public-tag-rules
if BYPASS_STATE=nonempty "$verify" --public-tag-rules >/dev/null 2>&1; then
  echo 'accepted visible nonempty bypass list in publication subset' >&2
  exit 1
fi

for mutation in '.required_status_checks.strict=false' '.enforce_admins.enabled=false' '.allow_force_pushes.enabled=true' '.deployment_branch_policy.protected_branches=false' '.protection_rules=[{type:"wait_timer"}]' '.conditions.ref_name.exclude=["refs/tags/v1"]' '.rules=[]' 'del(.bypass_actors)'; do
  if MUTATE="$mutation" "$verify" >/dev/null 2>&1; then
    echo "accepted $mutation" >&2
    exit 1
  fi
done
MUTATE='del(.bypass_actors)' "$verify" --public-tag-rules
