#!/usr/bin/env bash
set -euo pipefail
sha="$1"
[[ "$sha" =~ ^[a-f0-9]{40}$ ]] || exit 2
api="repos/$GITHUB_REPOSITORY/commits/$sha"
# Codecov reports through either the Checks API or its bot's commit statuses.
# Require both targets and reject conflicting or unsuccessful results.
while true; do
  checks="$(gh api "$api/check-runs?filter=latest&per_page=100")"
  statuses="$(gh api "$api/statuses?per_page=100")"
  verdict="$(printf '%s\n%s\n' "$checks" "$statuses" | jq -sr '
    .[0].check_runs as $checks | .[1] as $statuses |
    [("codecov/project","codecov/patch") as $name |
      [($checks[] | select(.name==$name and .app.id==254) | .conclusion // "pending"),
       first($statuses[] | select(.context==$name and .creator.id==22429695) | .state)] |
      if length==0 then "pending" else .[] end
    ] | if all(.=="success") then "success"
        elif any(.!="pending" and .!="success") then "failure"
        else "pending" end')"
  echo "Codecov project and patch for $sha: $verdict"
  case "$verdict" in
    success) exit 0 ;;
    pending) sleep 10 ;;
    *) exit 1 ;;
  esac
done
