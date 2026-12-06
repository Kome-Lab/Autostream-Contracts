"""Evaluate the fixed Contracts PR using trusted files and Git objects only."""

import hashlib
import http.client
import json
import os
import re
import subprocess
from pathlib import Path

from trusted_preservation import evaluate

REPOSITORY = "Kome-Lab/Autostream-Contracts"
REPOSITORY_ID = 1277646412
PR_NUMBER = 1
FEATURE = "codex/v3-evidence-contracts-20261112"
BASE = "v3-dev"
TRUSTED_REF = "refs/heads/main"
WORKFLOW = ".github/workflows/trusted-contracts-preservation.yml"
CLONE_URL = f"https://github.com/{REPOSITORY}.git"
SCRIPTS = Path(__file__).resolve().parent
OID = re.compile(r"[0-9a-f]{40}")
POLICY_VERSION = re.compile(r"[a-z0-9][a-z0-9-]{0,31}")


class Blocked(Exception):
    """A bounded diagnostic with no response body, credential, or untrusted text."""


def git(repo, *args):
    env = dict(os.environ)
    for name in ("GH_TOKEN", "GITHUB_TOKEN"):
        env.pop(name, None)
    env.update(GIT_TERMINAL_PROMPT="0", GIT_NO_REPLACE_OBJECTS="1")
    try:
        result = subprocess.run(
            ["git", "-C", str(repo), *args],
            env=env, stdin=subprocess.DEVNULL, capture_output=True, timeout=60,
        )
    except (OSError, subprocess.TimeoutExpired) as exc:
        raise Blocked("git invocation failed") from exc
    if result.returncode != 0:
        raise Blocked("git object acquisition or read failed")
    return result.stdout.decode("ascii").strip()


def snapshot():
    connection = http.client.HTTPSConnection("api.github.com", timeout=20)
    try:
        connection.request(
            "GET", f"/repos/{REPOSITORY}/pulls/{PR_NUMBER}",
            headers={
                "Authorization": "Bearer " + os.environ["GH_TOKEN"],
                "Accept": "application/vnd.github+json",
                "X-GitHub-Api-Version": "2026-03-10",
                "User-Agent": "contracts-trusted-preservation",
            },
        )
        response = connection.getresponse()
        if response.status != 200:
            raise Blocked("GitHub PR read failed")
        body = response.read(1_000_001)
        if len(body) > 1_000_000:
            raise Blocked("GitHub PR response exceeded the size limit")
    finally:
        connection.close()
    value = json.loads(body)
    head, base = value["head"], value["base"]
    if any(
        entry["repo"]["id"] != REPOSITORY_ID or entry["repo"]["full_name"] != REPOSITORY
        for entry in (head, base)
    ):
        raise Blocked("PR crossed the approved repository boundary")
    return {
        "repository": REPOSITORY, "repository_id": REPOSITORY_ID,
        "pr_number": value["number"],
        "head_ref": head["ref"], "base_ref": base["ref"],
        "head": head["sha"], "base": base["sha"],
        "open": value["state"] == "open" and value["draft"] is False and value["merged"] is False,
    }


def verify_context(repo):
    expected = {
        "GITHUB_EVENT_NAME": "workflow_dispatch",
        "GITHUB_REF": TRUSTED_REF,
        "GITHUB_REPOSITORY": REPOSITORY,
        "GITHUB_REPOSITORY_ID": str(REPOSITORY_ID),
        "GITHUB_WORKFLOW_REF": f"{REPOSITORY}/{WORKFLOW}@{TRUSTED_REF}",
    }
    if any(os.environ.get(name) != value for name, value in expected.items()):
        raise Blocked("unapproved workflow context")
    workflow_sha = os.environ.get("GITHUB_WORKFLOW_SHA", "")
    if not OID.fullmatch(workflow_sha) or git(repo, "rev-parse", "HEAD") != workflow_sha:
        raise Blocked("trusted checkout does not match workflow SHA")
    return {
        "workflow_ref": expected["GITHUB_WORKFLOW_REF"], "workflow_sha": workflow_sha,
        "workflow_file_sha256": hashlib.sha256((repo / WORKFLOW).read_bytes()).hexdigest(),
        "checker_sha256": hashlib.sha256((SCRIPTS / "trusted_preservation.py").read_bytes()).hexdigest(),
        "runner_sha256": hashlib.sha256(Path(__file__).read_bytes()).hexdigest(),
        "run_id": int(os.environ["GITHUB_RUN_ID"]), "attempt": int(os.environ["GITHUB_RUN_ATTEMPT"]),
    }


def run(repo):
    context = verify_context(repo)
    version = os.environ.get("POLICY_VERSION", "")
    if not POLICY_VERSION.fullmatch(version):
        raise Blocked("invalid policy selector")
    policy_path = SCRIPTS / f"trusted_preservation_policy_{version}.json"
    if not policy_path.is_file() or policy_path.is_symlink() or policy_path.stat().st_size > 100_000:
        raise Blocked("approved policy is unavailable")
    raw = policy_path.read_bytes()
    policy = json.loads(raw)
    request = {label: os.environ.get(key, "") for label, key in (
        ("head", "EXPECTED_HEAD"), ("base", "EXPECTED_BASE"), ("tree", "EXPECTED_TREE"),
    )}
    if any(not OID.fullmatch(oid) for oid in request.values()):
        raise Blocked("candidate identity inputs must be exact object IDs")
    if policy.get("version") != version or any(
        policy.get(f"expected_{key}") != value for key, value in request.items()
    ):
        raise Blocked("requested objects do not match the approved policy")
    current = snapshot()
    if (
        current["pr_number"] != PR_NUMBER or current["head_ref"] != FEATURE or current["base_ref"] != BASE
        or not current["open"] or current["head"] != request["head"] or current["base"] != request["base"]
    ):
        raise Blocked("candidate no longer matches the requested PR snapshot")
    for expected_oid in (request["head"], request["base"]):
        git(repo, "fetch", "--quiet", "--depth=32", "--no-tags", "--no-recurse-submodules", CLONE_URL, expected_oid)
        if git(repo, "rev-parse", "--verify", "FETCH_HEAD^{commit}") != expected_oid:
            raise Blocked("GitHub did not return the approved object")
    verdict = evaluate(repo, policy, current, version)
    if snapshot() != current:
        raise Blocked("PR identity changed during evaluation")
    return {
        **verdict, **context, "policy_version": version,
        "policy_sha256": hashlib.sha256(raw).hexdigest(),
        "candidate_head": request["head"], "candidate_base": request["base"],
        "candidate_tree": request["tree"], "pull_request": PR_NUMBER,
    }


def main():
    repo = SCRIPTS.parents[1]
    receipt = Path(os.environ["RUNNER_TEMP"]) / "trusted-contracts-preservation-receipt.json"
    try:
        result = run(repo)
    except Blocked as exc:
        result = {"status": "BLOCKED", "reason": str(exc)}
    except (OSError, ValueError, KeyError, TypeError, AttributeError, http.client.HTTPException):
        result = {"status": "BLOCKED", "reason": "trusted input or service error"}
    payload = json.dumps(result, indent=2, sort_keys=True) + "\n"
    receipt.write_text(payload, encoding="utf-8")
    print(payload, end="")
    return 0 if result["status"] in {"AUTHORIZED", "BASELINE_OBSERVED"} else 1


if __name__ == "__main__":
    raise SystemExit(main())
