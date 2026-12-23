#!/usr/bin/env python3
"""Request and consume full settings verification executed only on trusted main."""

import argparse
import datetime
import json
import os
from pathlib import Path
import re
import secrets
import subprocess
import sys
import time

REPO = "pmenglund/codex-sdk-go"
API = f"repos/{REPO}"
WORKFLOW = ".github/workflows/release-settings.yml"
ENVIRONMENT = "settings-verification"
MAX_AGE = 600


def require(condition, message):
    if not condition:
        raise ValueError(message)


def sha(value):
    require(re.fullmatch(r"[0-9a-f]{40}", value or ""), "Expected an exact lowercase commit SHA")
    return value


def api(endpoint, body=None):
    command = ["gh", "api", "--hostname", "github.com", API + ("/" + endpoint if endpoint else "")]
    if body is not None:
        command += ["--method", "POST", "--input", "-"]
    result = subprocess.run(command, input=json.dumps(body) if body is not None else None,
                            text=True, capture_output=True, check=False, timeout=30)
    # Do not forward credential-bearing process output or arbitrary API error text.
    require(result.returncode == 0, f"GitHub API denied or failed: {endpoint}")
    return json.loads(result.stdout) if result.stdout.strip() else None


def environment():
    data = api(f"environments/{ENVIRONMENT}")
    require(data.get("name") == ENVIRONMENT and
            data.get("deployment_branch_policy") == {
                "protected_branches": True, "custom_branch_policies": False} and
            [rule.get("type") for rule in data.get("protection_rules", [])] == ["branch_policy"],
            "Verifier environment missing or policy drifted; draft remains blocked")


def current_main():
    branch = api("branches/main")
    require(branch.get("name") == "main" and branch.get("protected") is True,
            "Expected protected main")
    return sha(branch["commit"]["sha"])


def context(pr, head, base, candidate=False):
    sha(head)
    sha(base)
    require(current_main() == base, "Main moved; request a new settings verdict")
    if candidate:
        comparison = api(f"compare/{head}...{base}")
        require(comparison.get("status") in ("ahead", "identical") and
                comparison.get("merge_base_commit", {}).get("sha") == head,
                "Release candidate is not an ancestor of the verified main")
    elif pr:
        data = api(f"pulls/{pr}")
        require(data.get("number") == pr and data.get("state") == "open" and
                data.get("merged") is False and data.get("draft") is False and
                data.get("head", {}).get("sha") == head and
                data.get("base", {}).get("sha") == base and
                data.get("base", {}).get("ref") == "main" and
                data.get("base", {}).get("repo", {}).get("full_name") == REPO,
                "PR head/base, target, or readiness changed; request a new verdict")
    else:
        require(head == base, "Main preflight must identify exactly the trusted main commit")


def title(pr, head, base, request):
    require(re.fullmatch(r"[0-9a-f]{32}", request or ""), "Invalid request identifier")
    return f"Settings {request} pr={pr} head={head} base={base}"


def workflow():
    repo = api("")
    require(repo.get("full_name") == REPO and repo.get("default_branch") == "main",
            "Unexpected repository or default branch")
    data = api("actions/workflows/release-settings.yml")
    require(data.get("path") == WORKFLOW and data.get("state") == "active" and
            isinstance(data.get("id"), int), "Trusted settings workflow missing or disabled")
    return repo["id"], data["id"]


def timestamp(value):
    return datetime.datetime.fromisoformat(value.replace("Z", "+00:00")).timestamp()


def verdict(run, identity, pr, head, base, request):
    repo_id, workflow_id = identity
    require(run.get("repository", {}).get("id") == repo_id and
            run.get("head_repository", {}).get("id") == repo_id and
            run.get("repository", {}).get("full_name") == REPO and
            run.get("head_repository", {}).get("full_name") == REPO and
            run.get("workflow_id") == workflow_id and
            run.get("path") in (WORKFLOW, WORKFLOW + "@main", WORKFLOW + "@refs/heads/main") and
            run.get("event") == "workflow_dispatch" and run.get("head_branch") == "main" and
            run.get("head_sha") == base and run.get("display_title") == title(pr, head, base, request),
            "Settings run identity or exact head/base binding does not match")
    require(run.get("status") == "completed" and run.get("conclusion") == "success",
            "Full settings verification has not succeeded")
    now = time.time()
    for field in ("created_at", "run_started_at", "updated_at"):
        age = now - timestamp(run[field])
        require(0 <= age <= MAX_AGE, "Settings evidence is stale or future-dated")
    context(pr, head, base)
    return {"run_id": run["id"], "run_url": f"https://github.com/{REPO}/actions/runs/{run['id']}",
            "pr": pr, "head_sha": head, "base_sha": base, "request_id": request}


def request_run(args):
    identity = workflow()
    environment()  # Do not dispatch before the separately provisioned environment exists.
    base = args.base or current_main()
    head = args.head or base
    require(not args.pr or (args.head and args.base), "PR verification needs the reviewed --head and --base")
    context(args.pr, head, base)
    request = secrets.token_hex(16)
    expected_title = title(args.pr, head, base, request)
    api("actions/workflows/release-settings.yml/dispatches", {
        "ref": "main", "inputs": {"pr_number": str(args.pr), "head_sha": head,
                                  "base_sha": base, "request_id": request}})
    deadline = time.monotonic() + MAX_AGE
    announced = False
    while time.monotonic() < deadline:
        context(args.pr, head, base)
        runs = api(f"actions/workflows/{identity[1]}/runs?event=workflow_dispatch&head_sha={base}&per_page=100")
        matches = [run for run in runs["workflow_runs"] if run.get("display_title") == expected_title]
        require(len(matches) <= 1, "Ambiguous settings runs")
        if matches:
            run_id = matches[0]["id"]
            require(isinstance(run_id, int) and run_id > 0, "Invalid settings run ID")
            if not announced:
                print(f"Waiting for https://github.com/{REPO}/actions/runs/{run_id}", file=sys.stderr)
                announced = True
            run = api(f"actions/runs/{run_id}")
            if run.get("status") == "completed":
                print(json.dumps(verdict(run, identity, args.pr, head, base, request)))
                return
        time.sleep(5)
    raise ValueError("No successful settings verdict before timeout; inspect Actions and request again")


def produce():
    # This entry point executes only in the trusted workflow checkout, never PR code.
    require(os.environ.get("GITHUB_ACTIONS") == "true" and
            os.environ.get("GITHUB_REPOSITORY") == REPO and
            os.environ.get("GITHUB_REF") == "refs/heads/main" and
            os.environ.get("GITHUB_REF_PROTECTED") == "true",
            "Settings verifier must execute on protected main in this repository")
    require(bool(os.environ.get("GH_TOKEN")),
            "Full attestation unavailable: credential design unresolved (SETTINGS_READ_TOKEN unset)")
    base = sha(os.environ.get("GITHUB_SHA", ""))
    checked_out = subprocess.check_output(["git", "rev-parse", "HEAD"], text=True).strip()
    require(checked_out == base, "Verifier checkout differs from trusted workflow SHA")
    candidate = os.environ.get("CANDIDATE_SHA", "")
    event = os.environ.get("GITHUB_EVENT_NAME")
    workflow_ref = os.environ.get("GITHUB_WORKFLOW_REF")
    if candidate:
        require(event in ("push", "workflow_dispatch") and workflow_ref in (
            f"{REPO}/.github/workflows/main.yml@refs/heads/main",
            f"{REPO}/.github/workflows/release.yml@refs/heads/main"), "Unexpected release caller")
        pr, head = 0, sha(candidate)
    else:
        require(event == "workflow_dispatch" and
                workflow_ref == f"{REPO}/{WORKFLOW}@refs/heads/main", "Unexpected verifier invocation")
        number = os.environ.get("PR_NUMBER", "")
        require(re.fullmatch(r"0|[1-9][0-9]*", number), "Invalid PR number")
        pr, head = int(number), sha(os.environ.get("EXPECTED_HEAD", ""))
        require(os.environ.get("EXPECTED_BASE") == base, "Requested base differs from trusted workflow SHA")
        title(pr, head, base, os.environ.get("REQUEST_ID", ""))
    environment()
    context(pr, head, base, candidate=bool(candidate))
    script = Path(__file__).resolve().with_name("verify-release-settings.sh")
    result = subprocess.run(["bash", str(script)], env={**os.environ, "GH_HOST": "github.com"},
                            text=True, capture_output=True, check=False, timeout=120)
    # Forward only fixed classifications from the trusted checker, never raw process output.
    failures = {
        3: "Full attestation unavailable: bypass_actors was omitted; credential/attestation design remains blocked",
        4: "Invalid tag attestation: bypass_actors must be an explicit array",
        5: "Tag policy drift: bypass_actors is nonempty",
    }
    require(result.returncode == 0, failures.get(result.returncode,
            "Full settings check failed: API access unavailable or policy drift; draft remains blocked"))
    environment()
    context(pr, head, base, candidate=bool(candidate))
    verified = int(time.time())
    with open(os.environ["GITHUB_OUTPUT"], "a", encoding="utf-8") as output:
        output.write(f"candidate_sha={head}\nbase_sha={base}\nverified_at={verified}\n")
    print(f"Full settings verified for head {head}, main {base}, PR {pr}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="command", required=True)
    request = commands.add_parser("request", help="Dispatch trusted main and require fresh exact-context evidence")
    request.add_argument("--pr", type=int, default=0)
    request.add_argument("--head")
    request.add_argument("--base")
    verify = commands.add_parser("verify", help="Revalidate an existing run against the exact request")
    verify.add_argument("run", type=int)
    verify.add_argument("--pr", type=int, default=0)
    verify.add_argument("--head", required=True)
    verify.add_argument("--base", required=True)
    verify.add_argument("--request-id", required=True)
    commands.add_parser("produce", help="Trusted Actions entry point; never run against a candidate checkout")
    commands.add_parser("environment", help="Require pre-existing restricted verifier environment")
    args = parser.parse_args()
    require(getattr(args, "pr", 0) >= 0, "Invalid PR number")
    if args.command == "request":
        request_run(args)
    elif args.command == "verify":
        require(args.run > 0, "Invalid run ID")
        environment()
        print(json.dumps(verdict(api(f"actions/runs/{args.run}"), workflow(), args.pr,
                                 args.head, args.base, args.request_id)))
    elif args.command == "produce":
        produce()
    else:
        environment()


if __name__ == "__main__":
    try:
        main()
    except (ValueError, KeyError, TypeError, OSError, subprocess.SubprocessError) as error:
        print(f"Settings verification stopped: {error}", file=sys.stderr)
        sys.exit(1)
