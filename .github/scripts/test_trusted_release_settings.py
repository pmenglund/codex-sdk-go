"""Offline tests of the actual requester, trusted producer, and publication gate."""

import importlib.util
import json
import os
from pathlib import Path
import shutil
import re
import subprocess
import tempfile
import textwrap
import unittest
from unittest import mock

ROOT = Path(__file__).resolve().parents[2]
SCRIPT = ROOT / ".github/scripts/trusted-release-settings.py"
REPO = "pmenglund/codex-sdk-go"
HEAD = "b" * 40
REQUEST = "d" * 32
TOKEN = "fixture-read-token-do-not-log"

FAKE_GH = r'''#!/usr/bin/env python3
import datetime,json,os,pathlib,sys
p=pathlib.Path(os.environ['FIXTURE_ROOT']); scenario=os.environ.get('SCENARIO','')
args=sys.argv[1:]; endpoint=next(x for x in args if x.startswith('repos/'))
prefix='repos/pmenglund/codex-sdk-go'; route=endpoint[len(prefix):].lstrip('/')
state=json.loads((p/'state.json').read_text())
def save(): (p/'state.json').write_text(json.dumps(state))
def fail():
    print('Resource not accessible by integration (HTTP 403)',file=sys.stderr);sys.exit(1)
if scenario=='403': fail()
base=os.environ['FIXTURE_BASE']; head='b'*40; repo={'id':123,'full_name':'pmenglund/codex-sdk-go'}
if route=='': data={**repo,'default_branch':'main'}
elif route=='actions/workflows/release-settings.yml':
    if scenario=='missing_workflow': fail()
    data={'id':7,'path':'.github/workflows/release-settings.yml','state':'active'}
elif route.startswith('environments/'):
    if scenario in ('missing_environment','environment_403'): fail()
    data={'name':route.split('/')[-1], 'deployment_branch_policy':{
      'protected_branches':True,'custom_branch_policies':False},'protection_rules':[{'type':'branch_policy'}]}
    if scenario=='environment_drift': data['protection_rules']=[{'type':'required_reviewers'}]
elif route=='branches/main':
    state['branch_reads']=state.get('branch_reads',0)+1;save()
    value='c'*40 if scenario=='moved_main' and state['branch_reads']>1 else base
    data={'name':'main','protected':True,'commit':{'sha':value}}
    if '--jq' in args: print(value);sys.exit(0)
elif route.startswith('pulls/'):
    state['pr_reads']=state.get('pr_reads',0)+1;save()
    data={'number':int(route.split('/')[-1]),'state':'open','merged':False,'draft':False,
      'head':{'sha':head},'base':{'sha':base,'ref':'main','repo':repo}}
    if scenario=='moved_head' and state['pr_reads']>1: data['head']['sha']='c'*40
    if scenario=='wrong_head': data['head']['sha']='c'*40
    if scenario=='wrong_base': data['base']['sha']='c'*40
elif route.startswith('compare/'):
    data={'status':'ahead','merge_base_commit':{'sha':head}}
    if scenario=='non_ancestor': data['status']='diverged'
elif route.endswith('/dispatches'):
    body=json.load(sys.stdin);assert body['ref']=='main';state['request']=body['inputs'];save();sys.exit(0)
elif route=='branches/main/protection':
    if scenario=='settings_403': fail()
    names=['Go 1.26','Go 1.27','Coverage report','codecov/project','codecov/patch']
    data={'required_status_checks':{'strict':True,'checks':[
      {'context':n,'app_id':254 if n.startswith('codecov/') else 15368} for n in names]},
      'enforce_admins':{'enabled':True},'allow_force_pushes':{'enabled':False},'required_pull_request_reviews':{}}
    if scenario=='settings_drift': data['required_status_checks']['strict']=False
    if scenario=='wrong_app': data['required_status_checks']['checks'][0]['app_id']=254
elif route.startswith('rulesets/'):
    # This is synthetic API evidence, not a claim about read-only credentials.
    data={'target':'tag','enforcement':'active',
      'conditions':{'ref_name':{'include':['refs/tags/v*'],'exclude':[]}},
      'rules':[{'type':'deletion'},{'type':'non_fast_forward'}]}
    state=os.environ.get('BYPASS_STATE','omitted')
    if state=='empty':data['bypass_actors']=[]
    if state=='nonempty':data['bypass_actors']=[{'actor_id':1,'actor_type':'Integration','bypass_mode':'always'}]
    if state=='invalid':data['bypass_actors']=None
    if scenario=='hidden_bypass':data.pop('bypass_actors',None)
elif route.startswith('actions/runs/') or route.startswith('actions/workflows/7/runs?'):
    req=state['request']; ts=(datetime.datetime.now(datetime.timezone.utc)-datetime.timedelta(
      seconds=700 if scenario=='stale' else 5)).isoformat()
    run={'id':42,'repository':repo,'head_repository':repo,'workflow_id':7,
      'path':'.github/workflows/release-settings.yml','event':'workflow_dispatch',
      'head_branch':'main','head_sha':base,'display_title':f"Settings {req['request_id']} pr={req['pr_number']} head={req['head_sha']} base={req['base_sha']}",
      'status':'completed','conclusion':'success','created_at':ts,'run_started_at':ts,'updated_at':ts}
    mutations={'run_sha':('head_sha','c'*40),'run_workflow':('workflow_id',8),
      'run_path':('path','.github/workflows/tests.yml'),'run_event':('event','pull_request_target'),
      'run_branch':('head_branch','feature'),'run_title':('display_title','unbound success'),
      'failure':('conclusion','failure'),'missing_verdict':('conclusion',None),
      'missing_status':('status',None),'future':('updated_at','2999-01-01T00:00:00Z')}
    if scenario in mutations: key,value=mutations[scenario];run[key]=value
    if scenario=='foreign_repo':run['head_repository']={'id':999,'full_name':'attacker/fork'}
    data={'workflow_runs':[run]} if route.startswith('actions/workflows/') else run
    if scenario=='duplicate' and route.startswith('actions/workflows/'): data['workflow_runs'].append(run)
else: raise SystemExit('Unexpected fixture API route: '+route)
print(json.dumps(data))
'''


class EntryPoints(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        scripts = self.root / ".github/scripts"
        scripts.mkdir(parents=True)
        for name in (SCRIPT.name, "verify-release-settings.sh"):
            shutil.copy(ROOT / ".github/scripts" / name, scripts / name)
        self.script = scripts / SCRIPT.name
        self.run_git("init", "-q")
        self.run_git("-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid",
                     "commit", "--allow-empty", "-qm", "Fixture")
        self.base = self.run_git("rev-parse", "HEAD").strip()
        binary = self.root / "bin"
        binary.mkdir()
        (binary / "gh").write_text(FAKE_GH)
        (binary / "gh").chmod(0o755)
        self.env = {**os.environ, "PATH": str(binary) + os.pathsep + os.environ["PATH"],
                    "FIXTURE_ROOT": str(self.root), "FIXTURE_BASE": self.base,
                    "GH_TOKEN": TOKEN, "GITHUB_ACTIONS": "true", "GITHUB_REPOSITORY": REPO,
                    "GITHUB_REF": "refs/heads/main", "GITHUB_REF_PROTECTED": "true",
                    "GITHUB_SHA": self.base, "GITHUB_EVENT_NAME": "workflow_dispatch",
                    "GITHUB_WORKFLOW_REF": f"{REPO}/.github/workflows/release-settings.yml@refs/heads/main",
                    "GITHUB_OUTPUT": str(self.root / "output"), "PR_NUMBER": "53",
                    "EXPECTED_HEAD": HEAD, "EXPECTED_BASE": self.base, "REQUEST_ID": REQUEST,
                    "CANDIDATE_SHA": "", "BYPASS_STATE": "empty"}
        self.reset()

    def reset(self):
        (self.root / "output").unlink(missing_ok=True)
        (self.root / "state.json").write_text(json.dumps({"request": {
            "pr_number": "53", "head_sha": HEAD, "base_sha": self.base, "request_id": REQUEST}}))

    def run_git(self, *args):
        return subprocess.check_output(["git", *args], cwd=self.root, text=True)

    def command(self, *args, ok=True, **env):
        result = subprocess.run(["python3", str(self.script), *args], cwd=self.root,
                                env={**self.env, **env}, text=True, capture_output=True, check=False)
        self.assertNotIn(TOKEN, result.stdout + result.stderr)
        self.assertEqual(result.returncode == 0, ok, result.stdout + result.stderr)
        return result

    def verify(self, **kwargs):
        return self.command("verify", "42", "--pr", "53", "--head", HEAD,
                            "--base", self.base, "--request-id", REQUEST, **kwargs)

    def test_dispatch_and_consume_exact_pr(self):
        result = self.command("request", "--pr", "53", "--head", HEAD, "--base", self.base)
        self.assertEqual(json.loads(result.stdout)["head_sha"], HEAD)
        self.assertEqual(json.loads((self.root / "state.json").read_text())["request"]["base_sha"], self.base)

    def test_main_preflight(self):
        result = self.command("request")
        self.assertEqual(json.loads(result.stdout)["head_sha"], self.base)

    def test_producer_full_policy(self):
        self.command("produce")
        self.assertIn("candidate_sha=" + HEAD, (self.root / "output").read_text())
        for scenario in ("settings_403", "settings_drift", "wrong_app", "hidden_bypass",
                         "environment_drift", "missing_environment", "moved_head", "moved_main"):
            with self.subTest(scenario=scenario):
                self.reset()
                self.command("produce", ok=False, SCENARIO=scenario)

    def test_missing_credential_and_untrusted_invocation(self):
        for env in ({"GH_TOKEN": ""}, {"GITHUB_REF": "refs/heads/feature"},
                    {"GITHUB_REF_PROTECTED": "false"}, {"GITHUB_SHA": "c" * 40},
                    {"EXPECTED_BASE": "c" * 40}, {"GITHUB_EVENT_NAME": "pull_request_target"},
                    {"REQUEST_ID": "$(false)"}, {"GITHUB_REPOSITORY": "attacker/fork"}):
            with self.subTest(env=env):
                self.command("produce", ok=False, **env)

    def test_bypass_evidence_states_are_distinct(self):
        self.command("produce", BYPASS_STATE="empty")
        for state, message in (("omitted", "bypass_actors was omitted"),
                               ("nonempty", "bypass_actors is nonempty"),
                               ("invalid", "bypass_actors must be an explicit array")):
            self.reset()
            with self.subTest(state=state):
                result = self.command("produce", ok=False, BYPASS_STATE=state)
                self.assertIn(message, result.stderr)
                self.assertNotIn("Full settings verified", result.stdout)
                self.assertFalse((self.root / "output").exists())

    def test_authenticated_environment_read_fails_closed(self):
        result = self.command("environment", ok=False, SCENARIO="environment_403")
        self.assertIn("GitHub API denied or failed: environments/settings-verification", result.stderr)
        self.command("request", ok=False, SCENARIO="environment_403")
        self.command("produce", ok=False, SCENARIO="environment_403")

    def test_actions_read_is_explicit_through_relevant_callers(self):
        def job(filename, name):
            text = (ROOT / ".github/workflows" / filename).read_text().split("\njobs:\n", 1)[1]
            return re.search(rf"(?ms)^  {name}:\n(.*?)(?=^  [a-zA-Z0-9_-]+:\n|\Z)", text).group(1)

        for filename, name in (("main.yml", "release"), ("release.yml", "settings"),
                               ("release-settings.yml", "context")):
            with self.subTest(workflow=filename, job=name):
                block = job(filename, name)
                permissions = re.search(r"(?m)^    permissions:\n((?:      [^\n]+\n)+)", block)
                self.assertIsNotNone(permissions)
                self.assertIn("      actions: read\n", permissions.group(1))
        self.assertNotIn("actions: read", job("release.yml", "publish-tag"))
        self.assertNotIn("actions: read", job("release.yml", "quality"))
        self.assertNotIn("actions: read", job("release.yml", "e2e"))
        self.assertNotIn("actions: read", job("release-settings.yml", "verify"))

    def test_consumer_rejects_wrong_stale_and_missing_verdicts(self):
        self.verify()
        for scenario in ("403", "run_sha", "run_workflow", "run_path", "run_event", "run_branch",
                         "run_title", "foreign_repo", "failure", "missing_verdict", "missing_status",
                         "stale", "future", "wrong_head", "wrong_base"):
            with self.subTest(scenario=scenario):
                self.reset()
                self.verify(ok=False, SCENARIO=scenario)

    def test_request_fails_closed_before_or_after_dispatch(self):
        for scenario in ("403", "missing_workflow", "missing_environment", "environment_drift",
                         "moved_head", "moved_main", "duplicate"):
            with self.subTest(scenario=scenario):
                self.reset()
                self.command("request", "--pr", "53", "--head", HEAD, "--base", self.base,
                             ok=False, SCENARIO=scenario)

    def test_missing_run_times_out(self):
        spec = importlib.util.spec_from_file_location("settings", SCRIPT)
        module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(module)
        args = type("Args", (), {"pr": 0, "base": self.base, "head": self.base})()
        with mock.patch.dict(os.environ, self.env), mock.patch.object(module.time, "monotonic", side_effect=[0, 601]):
            with self.assertRaisesRegex(ValueError, "timeout"):
                module.request_run(args)

    def test_reusable_release_candidate(self):
        caller = f"{REPO}/.github/workflows/main.yml@refs/heads/main"
        self.command("produce", CANDIDATE_SHA=HEAD, GITHUB_EVENT_NAME="push", GITHUB_WORKFLOW_REF=caller)
        for scenario in ("non_ancestor", "moved_main", "settings_drift"):
            self.reset()
            self.command("produce", ok=False, SCENARIO=scenario, CANDIDATE_SHA=HEAD,
                         GITHUB_EVENT_NAME="push", GITHUB_WORKFLOW_REF=caller)
        self.command("produce", ok=False, CANDIDATE_SHA=HEAD, GITHUB_EVENT_NAME="pull_request",
                     GITHUB_WORKFLOW_REF=caller)

    def test_actual_publication_entry_point(self):
        workflow = (ROOT / ".github/workflows/release.yml").read_text()
        step = workflow.split("      - name: Require fresh full settings verdict", 1)[1].split("\n      - name:", 1)[0]
        command = textwrap.dedent(step.split("        run: |\n", 1)[1])
        self.assertIn("needs: [validate-release, quality, smoke, e2e, settings]", workflow)
        import time
        env = {**self.env, "CANDIDATE_SHA": HEAD, "SETTINGS_CANDIDATE": HEAD,
               "SETTINGS_BASE": self.base, "VERIFIED_AT": str(int(time.time()))}
        for change, ok in (({}, True), ({"SETTINGS_CANDIDATE": "c" * 40}, False),
                           ({"SETTINGS_BASE": "c" * 40}, False), ({"VERIFIED_AT": ""}, False),
                           ({"VERIFIED_AT": str(int(time.time()) - 700)}, False)):
            result = subprocess.run(["bash", "-euo", "pipefail", "-c", command], env={**env, **change},
                                    text=True, capture_output=True, check=False)
            self.assertEqual(result.returncode == 0, ok, result.stderr)


if __name__ == "__main__":
    unittest.main()
