#!/usr/bin/env bash
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
fixture="$(mktemp -d)"
trap 'rm -rf "$fixture"' EXIT
cat > "$fixture/gh" <<'FAKE'
#!/usr/bin/env bash
set -euo pipefail
[[ "$1" == api && "$2" == "repos/$GITHUB_REPOSITORY/commits/$SHA/"* ]]
case "$2" in
  */check-runs*)
    echo '{"check_runs":[{"name":"codecov/project","app":{"id":254},"conclusion":"success"},{"name":"codecov/patch","app":{"id":999},"conclusion":"success"}]}' ;;
  */statuses*)
    jq -n --arg state "$PATCH_STATE" '[{context:"codecov/patch",creator:{id:22429695},state:$state}]' ;;
  *) exit 2 ;;
esac
FAKE
printf '#!/usr/bin/env bash\nexit 42\n' > "$fixture/sleep"
chmod +x "$fixture/"*
export PATH="$fixture:$PATH" SHA="$(git rev-parse HEAD)" GITHUB_REPOSITORY=example/sdk
verify=.github/scripts/wait-release-coverage.sh
PATCH_STATE=success "$verify" "$SHA"
for state in failure pending; do
  result=0
  PATCH_STATE="$state" "$verify" "$SHA" >/dev/null || result=$?
  if [[ "$state" == failure ]]; then [[ "$result" == 1 ]]; else [[ "$result" == 42 ]]; fi
done
