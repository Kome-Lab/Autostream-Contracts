"""Evaluate an exact candidate with a policy supplied by the trusted checkout.

Only Git objects are inspected. A snapshot describes the already authenticated
pull request; the caller is responsible for its provenance and freshness.
"""

from __future__ import annotations

import hashlib
import os
import re
import subprocess
import threading
from dataclasses import dataclass
from pathlib import Path

MAX_CHANGES = 64
MAX_DIFF_BYTES = 64 * 1024
MAX_BLOB_BYTES = 2 * 1024 * 1024
GIT_TIMEOUT_SECONDS = 20

R18_PATHS = frozenset(
    "v3lifecycle/effectcontract/" + name
    for name in ("identity.go", "result_query.go", "state.go", "contract_test.go")
)
IDENTITY_FIELDS = {"repository", "repository_id", "pr_number", "head_ref", "base_ref"}
SNAPSHOT_FIELDS = IDENTITY_FIELDS | {"head", "base", "open"}
POLICY_FIELDS = IDENTITY_FIELDS | {
    "version",
    "prior_head",
    "r18_commit",
    "expected_base",
    "expected_head",
    "expected_tree",
    "mode",
    "changes",
}
CHANGE_FIELDS = {"path", "status", "before_sha256", "after_sha256", "mode"}
OID = re.compile(r"[0-9a-f]{40}")
DIGEST = re.compile(r"[0-9a-f]{64}")
VERSION = re.compile(r"[A-Za-z0-9][A-Za-z0-9._-]{0,63}")
REPOSITORY = re.compile(r"[A-Za-z0-9_.-]{1,100}/[A-Za-z0-9_.-]{1,100}")
PATH = re.compile(r"[A-Za-z0-9._/-]{1,512}")
RAW_CHANGE = re.compile(rb":([0-7]{6}) ([0-7]{6}) ([0-9a-f]{40}) ([0-9a-f]{40}) ([A-Z])")
ZERO_OID = "0" * 40


class Rejected(Exception):
    def __init__(self, status: str, reason: str):
        super().__init__(reason)
        self.status = status
        self.reason = reason


@dataclass(frozen=True)
class Change:
    status: str
    before: str
    after: str


def _matches(pattern: re.Pattern, value: object) -> bool:
    return isinstance(value, str) and pattern.fullmatch(value) is not None


def _path(value: object) -> bool:
    return _matches(PATH, value) and all(
        part and part.casefold() not in {".", "..", ".git"} for part in value.split("/")
    )


def _identity(data: dict) -> bool:
    return (
        _matches(REPOSITORY, data["repository"])
        and type(data["repository_id"]) is int
        and data["repository_id"] > 0
        and type(data["pr_number"]) is int
        and data["pr_number"] > 0
        and _path(data["head_ref"])
        and _path(data["base_ref"])
        and data["head_ref"] != data["base_ref"]
    )


def _ci_path(path: str) -> bool:
    return path.startswith(("scripts/ci/", ".github/workflows/")) and path.rsplit("/", 1)[-1] not in {
        "go.mod", "go.sum", "go.work", "go.work.sum"
    }


def _policy_changes(policy: dict) -> dict:
    if (
        not isinstance(policy, dict)
        or policy.keys() != POLICY_FIELDS
        or not _identity(policy)
        or not _matches(VERSION, policy["version"])
        or not all(_matches(OID, policy[name]) for name in (
            "prior_head", "r18_commit", "expected_base", "expected_head", "expected_tree"
        ))
        or policy["r18_commit"] == policy["prior_head"]
        or not isinstance(policy["changes"], list)
        or len(policy["changes"]) > MAX_CHANGES
    ):
        raise Rejected("BLOCKED", "invalid_trusted_policy")

    rows = {}
    folded_paths = set()
    for row in policy["changes"]:
        if not isinstance(row, dict) or row.keys() != CHANGE_FIELDS or not _path(row["path"]):
            raise Rejected("BLOCKED", "invalid_trusted_change")
        path = row["path"]
        added = row["status"] == "A"
        modified = row["status"] == "M"
        if (
            path.casefold() in folded_paths
            or row["mode"] != "100644"
            or not (added or modified)
            or not _matches(DIGEST, row["after_sha256"])
            or (added and row["before_sha256"] is not None)
            or (modified and not _matches(DIGEST, row["before_sha256"]))
            or (path in R18_PATHS and not added)
            or (path not in R18_PATHS and not _ci_path(path))
        ):
            raise Rejected("BLOCKED", "invalid_trusted_change")
        rows[path] = row
        folded_paths.add(path.casefold())

    if policy["mode"] == "baseline":
        if rows or policy["expected_head"] != policy["prior_head"]:
            raise Rejected("BLOCKED", "invalid_baseline_policy")
    elif policy["mode"] == "candidate":
        if not R18_PATHS.issubset(rows) or policy["expected_head"] == policy["prior_head"]:
            raise Rejected("BLOCKED", "incomplete_candidate_policy")
    else:
        raise Rejected("BLOCKED", "unknown_policy_mode")
    return rows


def _freeze_snapshot(snapshot: dict, policy: dict) -> None:
    if snapshot is None:
        raise Rejected("UNKNOWN", "pull_snapshot_unavailable")
    if (
        not isinstance(snapshot, dict)
        or snapshot.keys() != SNAPSHOT_FIELDS
        or not _identity(snapshot)
        or snapshot["open"] is not True
        or not all(_matches(OID, snapshot[name]) for name in ("head", "base"))
        or any(snapshot[field] != policy[field] for field in IDENTITY_FIELDS)
    ):
        raise Rejected("INVALID_CANDIDATE", "invalid_pull_snapshot")
    if snapshot["base"] != policy["expected_base"]:
        raise Rejected("BASELINE_MISMATCH", "different_base")
    if snapshot["head"] != policy["expected_head"]:
        raise Rejected("UNAUTHORIZED", "different_head")


def _git(repo: Path, *args: str, limit: int = 512) -> bytes:
    env = {key: value for key, value in os.environ.items() if not key.upper().startswith("GIT_")}
    env.update(
        GIT_CONFIG_GLOBAL=os.devnull,
        GIT_CONFIG_NOSYSTEM="1",
        GIT_NO_REPLACE_OBJECTS="1",
        GIT_NO_LAZY_FETCH="1",
        GIT_OPTIONAL_LOCKS="0",
        GIT_TERMINAL_PROMPT="0",
    )
    command = [
        "git", "--no-pager", "-C", str(repo), "-c", "core.fsmonitor=false",
        "-c", "color.ui=false", *args,
    ]
    try:
        with subprocess.Popen(
            command, env=env, stdin=subprocess.DEVNULL,
            stdout=subprocess.PIPE, stderr=subprocess.DEVNULL,
        ) as proc:
            timed_out = threading.Event()

            def stop_on_timeout() -> None:
                if proc.poll() is None:
                    timed_out.set()
                    proc.kill()

            timer = threading.Timer(GIT_TIMEOUT_SECONDS, stop_on_timeout)
            timer.start()
            try:
                result = proc.stdout.read(limit + 1)
                if len(result) > limit:
                    proc.kill()
                    raise Rejected("BLOCKED", "git_output_limit")
                exit_code = proc.wait(timeout=GIT_TIMEOUT_SECONDS)
            finally:
                timer.cancel()
                if proc.poll() is None:
                    proc.kill()
            if timed_out.is_set() or exit_code != 0:
                raise Rejected("BLOCKED", "git_object_unavailable")
    except (OSError, subprocess.SubprocessError):
        raise Rejected("BLOCKED", "git_object_unavailable") from None
    return result


def _parents(repo: Path, commit: str) -> list[str]:
    values = _git(repo, "rev-list", "--parents", "-n", "1", commit).decode("ascii").split()
    if not values or values[0] != commit or not all(_matches(OID, value) for value in values):
        raise Rejected("INVALID_CANDIDATE", "invalid_commit_identity")
    return values[1:]


def _changes(repo: Path, base: str, head: str) -> dict[str, Change]:
    raw = _git(
        repo, "diff-tree", "-r", "--raw", "-z", "--no-commit-id", "--no-renames",
        "--no-ext-diff", "--no-textconv", "--abbrev=40", base, head, "--",
        limit=MAX_DIFF_BYTES,
    )
    if not raw:
        return {}
    fields = raw.split(b"\0")
    if fields[-1] or (len(fields) - 1) % 2 or (len(fields) - 1) // 2 > MAX_CHANGES:
        raise Rejected("INVALID_CANDIDATE", "invalid_diff")
    changes = {}
    for record, raw_path in zip(fields[0:-1:2], fields[1:-1:2]):
        matched = RAW_CHANGE.fullmatch(record)
        if matched is None:
            raise Rejected("INVALID_CANDIDATE", "invalid_change_record")
        path = raw_path.decode("ascii")
        if not _path(path) or path in changes:
            raise Rejected("INVALID_CANDIDATE", "invalid_change_path")
        old_mode, mode, before, after, status = (field.decode("ascii") for field in matched.groups())
        if not (
            mode == "100644"
            and after != ZERO_OID
            and (
                (status == "A" and old_mode == "000000" and before == ZERO_OID)
                or (status == "M" and old_mode == "100644" and before != ZERO_OID)
            )
        ):
            raise Rejected("UNAUTHORIZED", "unapproved_type_or_mode")
        changes[path] = Change(status, before, after)
    return changes


def _digest(repo: Path, oid: str) -> str:
    if _git(repo, "cat-file", "-t", oid, limit=16).strip() != b"blob":
        raise Rejected("INVALID_CANDIDATE", "non_blob_object")
    size = _git(repo, "cat-file", "-s", oid, limit=24).strip()
    if not size.isdigit() or int(size) > MAX_BLOB_BYTES:
        raise Rejected("BLOCKED", "blob_size_limit")
    blob = _git(repo, "cat-file", "blob", oid, limit=int(size))
    if len(blob) != int(size):
        raise Rejected("BLOCKED", "incomplete_blob")
    return hashlib.sha256(blob).hexdigest()


def evaluate(repo: Path, policy: dict, snapshot: dict, version: str) -> dict:
    """Return a bounded receipt without exposing candidate paths on rejection."""
    try:
        approved = _policy_changes(policy)
        if version != policy["version"]:
            raise Rejected("POLICY_VERSION_MISMATCH", "different_policy_version")
        _freeze_snapshot(snapshot, policy)
        head, base, prior = snapshot["head"], snapshot["base"], policy["prior_head"]

        merge_base = _git(repo, "merge-base", "--all", base, head).decode("ascii").strip()
        if merge_base != base:
            raise Rejected("BASELINE_MISMATCH", "different_merge_base")
        tree = _git(repo, "rev-parse", "--verify", head + "^{tree}").decode("ascii").strip()
        if tree != policy["expected_tree"]:
            raise Rejected("UNAUTHORIZED", "different_candidate_tree")

        observed = _changes(repo, prior, head)
        if observed.keys() != approved.keys():
            raise Rejected("UNAUTHORIZED", "different_change_set")

        baseline = policy["mode"] == "baseline"
        if not baseline:
            r18 = policy["r18_commit"]
            if _parents(repo, r18) != [prior] or (head != r18 and _parents(repo, head) != [r18]):
                raise Rejected("UNAUTHORIZED", "unapproved_commit_history")
            original = observed if head == r18 else _changes(repo, prior, r18)
            if original.keys() != R18_PATHS or any(
                original[path] != observed[path] or original[path].status != "A" for path in R18_PATHS
            ):
                raise Rejected("UNAUTHORIZED", "accepted_contract_changed")

        for path, row in approved.items():
            change = observed[path]
            if change.status != row["status"]:
                raise Rejected("UNAUTHORIZED", "different_change_type")
            if change.status == "M" and _digest(repo, change.before) != row["before_sha256"]:
                raise Rejected("BASELINE_MISMATCH", "different_before_blob")
            if _digest(repo, change.after) != row["after_sha256"]:
                raise Rejected("UNAUTHORIZED", "different_after_blob")
        return {
            "status": "BASELINE_OBSERVED" if baseline else "AUTHORIZED",
            "reason": "exact_objects_verified",
            "policy_version": policy["version"],
            "head": head,
            "base": base,
            "tree": tree,
            "merge_base": merge_base,
            "changes": [approved[path].copy() for path in sorted(approved)],
        }
    except Rejected as error:
        return {"status": error.status, "reason": error.reason}
    except UnicodeError:
        return {"status": "INVALID_CANDIDATE", "reason": "invalid_object_encoding"}
