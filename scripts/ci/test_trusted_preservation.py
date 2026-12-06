"""Offline preservation checks over inert commits in disposable bare repositories."""

import hashlib
import os
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch

import trusted_preservation
from trusted_preservation import evaluate


REPOSITORY = "Kome-Lab/Autostream-Contracts"
REPOSITORY_ID = 1277646412
HEAD_REF = "codex/v3-evidence-contracts-20261112"
BASE_REF = "v3-dev"
VERSION = "1"
R18_PATHS = (
    "v3lifecycle/effectcontract/identity.go",
    "v3lifecycle/effectcontract/result_query.go",
    "v3lifecycle/effectcontract/state.go",
    "v3lifecycle/effectcontract/contract_test.go",
)
CI_PATH = "scripts/ci/lifecycle_source_boundary.py"
CHECKER_PATH = "scripts/ci/trusted_preservation.py"
WORKFLOW_PATH = ".github/workflows/trusted-contracts-preservation.yml"
POLICY_PATH = "scripts/ci/trusted_preservation_policy_v1.json"
PROTECTED_PATH = "v3lifecycle/previous.go"
MODULE = "v3lifecycle/go.mod"
SUM = "go.sum"
DEPENDENCY_PIN = "fixtures/existing-dependency-pin.txt"

REJECTED = {
    "UNAUTHORIZED",
    "INVALID_CANDIDATE",
    "UNKNOWN",
    "POLICY_VERSION_MISMATCH",
    "BASELINE_MISMATCH",
    "BLOCKED",
}


def digest(content):
    return hashlib.sha256(content).hexdigest()


def change(path, after, before=None):
    return {
        "path": path,
        "status": "A" if before is None else "M",
        "before_sha256": None if before is None else digest(before),
        "after_sha256": digest(after),
        "mode": "100644",
    }


class SyntheticRepository:
    """Write Git objects and an index, with no checkout, remotes, or executable content."""

    def __init__(self, directory):
        self.repo = directory / "objects.git"
        config = directory / "empty.gitconfig"
        config.write_bytes(b"")
        self.env = {
            key: value
            for key, value in os.environ.items()
            if not key.upper().startswith("GIT_")
        }
        self.env.update(
            GIT_CONFIG_GLOBAL=str(config),
            GIT_CONFIG_NOSYSTEM="1",
            GIT_TERMINAL_PROMPT="0",
            GIT_AUTHOR_NAME="Synthetic contract fixture",
            GIT_AUTHOR_EMAIL="fixture@example.invalid",
            GIT_COMMITTER_NAME="Synthetic contract fixture",
            GIT_COMMITTER_EMAIL="fixture@example.invalid",
            GIT_AUTHOR_DATE="2026-01-01T00:00:00+00:00",
            GIT_COMMITTER_DATE="2026-01-01T00:00:00+00:00",
        )
        self.git("init", "--bare", "--object-format=sha1", str(self.repo), inside=False)

    def git(self, *args, data=None, inside=True):
        command = ["git"]
        if inside:
            command.extend(("-C", str(self.repo)))
        return subprocess.run(
            [*command, *args],
            input=data,
            check=True,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            env=self.env,
            timeout=20,
        ).stdout

    def object_id(self, *args, data=None):
        return self.git(*args, data=data).decode("ascii").strip()

    def blob(self, content):
        return self.object_id("hash-object", "-w", "--stdin", data=content)

    def commit(self, parent, label, *, contents=None, removals=(), modes=None):
        if parent is None:
            self.git("read-tree", "--empty")
        else:
            self.git("read-tree", "-i", "--reset", parent)
        entries = []
        for path, content in (contents or {}).items():
            entries.append(("100644", self.blob(content), path))
        entries.extend(("0", "0" * 40, path) for path in removals)
        for path, entry in (modes or {}).items():
            entries.append((*entry, path))
        if entries:
            data = "".join(f"{mode} {oid}\t{path}\0" for mode, oid, path in entries)
            self.git("update-index", "-z", "--index-info", data=data.encode("ascii"))
        return self.commit_tree(self.object_id("write-tree"), parent, label)

    def commit_tree(self, tree, parent, label):
        parents = () if parent is None else ("-p", parent)
        return self.object_id("commit-tree", tree, *parents, "-m", label)

    def tree(self, commit):
        return self.object_id("rev-parse", f"{commit}^{{tree}}")

    def with_irregular_path(self, parent, name):
        entries = self.git("ls-tree", "-z", parent)
        blob = self.blob(b"inert path-boundary fixture\n").encode("ascii")
        altered_tree = self.object_id(
            "mktree", "-z", data=entries + b"100644 blob " + blob + b"\t" + name + b"\0"
        )
        return self.commit_tree(altered_tree, parent, "synthetic irregular path")


class TrustedPreservationTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.temp = tempfile.TemporaryDirectory(prefix="contracts-preservation-")
        cls.addClassCleanup(cls.temp.cleanup)
        cls.fixture = SyntheticRepository(Path(cls.temp.name))
        cls.repo = cls.fixture.repo
        cls.original = {
            CI_PATH: b"previous CI metadata\n",
            CHECKER_PATH: b"previous checker metadata\n",
            WORKFLOW_PATH: b"previous workflow metadata\n",
            POLICY_PATH: b"previous policy metadata\n",
            PROTECTED_PATH: b"protected lifecycle bytes\n",
            MODULE: b"module example.invalid/fixtures\n",
            SUM: b"external-library fixture hash\n",
            DEPENDENCY_PIN: b"pinned dependency v1\n",
        }
        cls.accepted = {
            path: f"accepted fixture contents {i}\n".encode("ascii")
            for i, path in enumerate(R18_PATHS, start=1)
        }
        cls.base = cls.fixture.commit(None, "synthetic base", contents=cls.original)
        cls.prior = cls.fixture.commit(
            cls.base, "previous feature", contents={"feature.txt": b"known feature\n"}
        )
        cls.r18 = cls.fixture.commit(cls.prior, "accepted four files", contents=cls.accepted)
        cls.ci_bytes = b"independently approved CI metadata\n"
        cls.with_ci = cls.fixture.commit(
            cls.r18, "approved CI", contents={CI_PATH: cls.ci_bytes}
        )
        cls.r18_rows = [change(path, value) for path, value in cls.accepted.items()]
        cls.ci_row = change(CI_PATH, cls.ci_bytes, cls.original[CI_PATH])

    def policy(self, head=None, *, rows=None, **override):
        head = self.r18 if head is None else head
        policy = {
            "version": VERSION,
            "repository": REPOSITORY,
            "repository_id": REPOSITORY_ID,
            "pr_number": 1,
            "head_ref": HEAD_REF,
            "base_ref": BASE_REF,
            "prior_head": self.prior,
            "r18_commit": self.r18,
            "expected_base": self.base,
            "expected_head": head,
            "expected_tree": self.fixture.tree(head),
            "mode": "candidate",
            "changes": list(self.r18_rows if rows is None else rows),
        }
        policy.update(override)
        return policy

    def snapshot(self, head=None, **override):
        snapshot = {
            "repository": REPOSITORY,
            "repository_id": REPOSITORY_ID,
            "pr_number": 1,
            "head_ref": HEAD_REF,
            "base_ref": BASE_REF,
            "head": self.r18 if head is None else head,
            "base": self.base,
            "open": True,
        }
        snapshot.update(override)
        return snapshot

    def reject(self, policy, snapshot, version=VERSION):
        result = evaluate(self.repo, policy, snapshot, version)
        self.assertIn(result["status"], REJECTED, result)
        return result

    def reject_change(self, path, value):
        head = self.fixture.commit(self.r18, "unapproved change", contents={path: value})
        self.reject(self.policy(head), self.snapshot(head))

    def test_c1_01_exact_four(self):
        result = evaluate(self.repo, self.policy(), self.snapshot(), VERSION)
        self.assertEqual(result["status"], "AUTHORIZED", result)
        self.assertEqual(result["tree"], self.fixture.tree(self.r18))
        self.assertEqual(result["merge_base"], self.base)

    def test_c1_02_exact_four_and_approved_ci_change(self):
        added_path = "scripts/ci/approved-extension.json"
        added_bytes = b'{"fixture":"approved"}\n'
        candidate = self.fixture.commit(
            self.r18, "approved CI modification and addition",
            contents={CI_PATH: self.ci_bytes, added_path: added_bytes},
        )
        rows = [*self.r18_rows, self.ci_row, change(added_path, added_bytes)]
        policy = self.policy(candidate, rows=rows)
        result = evaluate(self.repo, policy, self.snapshot(candidate), VERSION)
        self.assertEqual(result["status"], "AUTHORIZED", result)
        self.assertEqual(result["tree"], self.fixture.tree(candidate))

    def test_c1_03_unapproved_fifth_path(self):
        self.reject_change("v3lifecycle/effectcontract/extra.go", b"unapproved file\n")

    def test_c1_04_unapproved_package(self):
        self.reject_change("v3lifecycle/other/extra.go", b"other package\n")

    def test_c1_05_protected_source(self):
        self.reject_change(PROTECTED_PATH, b"changed protected fixture\n")

    def test_c1_06_module_file(self):
        self.reject_change(MODULE, b"changed module fixture\n")

    def test_c1_07_dependency_sum(self):
        self.reject_change(SUM, b"changed dependency sum fixture\n")

    def test_c1_08_dependency_pin(self):
        self.reject_change(DEPENDENCY_PIN, b"changed dependency pin fixture\n")

    def test_c1_09_checker_change(self):
        self.reject_change(CHECKER_PATH, b"unapproved checker metadata\n")

    def test_c1_10_workflow_change(self):
        self.reject_change(WORKFLOW_PATH, b"unapproved workflow metadata\n")

    def test_c1_11_protected_deletion(self):
        head = self.fixture.commit(self.r18, "protected removal", removals=[PROTECTED_PATH])
        self.reject(self.policy(head), self.snapshot(head))

    def test_c1_12_unapproved_rename(self):
        head = self.fixture.commit(
            self.r18,
            "protected rename",
            removals=[PROTECTED_PATH],
            contents={"v3lifecycle/renamed.go": self.original[PROTECTED_PATH]},
        )
        self.reject(self.policy(head), self.snapshot(head))

    def test_c1_13_missing_baseline_object(self):
        self.reject(self.policy(prior_head="1" * 40), self.snapshot())

    def test_c1_14_diff_object_unavailable(self):
        head = self.fixture.commit(
            self.r18, "temporary diff target", contents={"lost-object.txt": b"temporary only\n"}
        )
        policy = self.policy(head)
        tree_object = policy["expected_tree"]
        path = self.repo / "objects" / tree_object[:2] / tree_object[2:]
        original = path.read_bytes()
        original_mode = path.stat().st_mode
        path.chmod(0o600)
        path.unlink()
        try:
            self.reject(policy, self.snapshot(head))
        finally:
            path.write_bytes(original)
            path.chmod(original_mode)

    def test_c2_01_allowed_path_wrong_hash(self):
        path = R18_PATHS[0]
        contents = {**self.accepted, path: b"different inert bytes\n"}
        head = self.fixture.commit(
            self.prior, "four paths with a different blob", contents=contents
        )
        result = self.reject(self.policy(head, r18_commit=head), self.snapshot(head))
        self.assertEqual(result["reason"], "different_after_blob", result)

    def test_c2_02_candidate_policy_rewrite(self):
        self.reject_change(POLICY_PATH, b"candidate-supplied policy metadata\n")

    def test_c2_03_candidate_claimed_checker_pass(self):
        self.reject_change(CHECKER_PATH, b"inert candidate verdict claim: pass\n")

    def test_c2_04_candidate_claimed_matching_check_name(self):
        self.reject_change(
            WORKFLOW_PATH, b"inert candidate check name: trusted-contracts-preservation\n"
        )

    def test_c2_05_old_head_success_reused(self):
        policy = self.policy(self.with_ci, rows=[*self.r18_rows, self.ci_row])
        self.reject(policy, self.snapshot(self.r18))

    def test_c2_06_stale_base_success_reused(self):
        new_base = self.fixture.commit(
            self.base, "new base", contents={"base-marker.txt": b"base advanced\n"}
        )
        result = self.reject(self.policy(), self.snapshot(base=new_base))
        self.assertEqual(result["status"], "BASELINE_MISMATCH", result)

    def test_c2_07_policy_version_mismatch(self):
        result = self.reject(self.policy(), self.snapshot(), "2")
        self.assertEqual(result["status"], "POLICY_VERSION_MISMATCH", result)

    def test_c2_08_wrong_file_mode(self):
        head = self.fixture.commit(
            self.r18,
            "executable index bit",
            modes={CI_PATH: ("100755", self.fixture.blob(self.ci_bytes))},
        )
        policy = self.policy(head, rows=[*self.r18_rows, self.ci_row])
        self.reject(policy, self.snapshot(head))

    def test_c2_09_symlink_or_submodule_replacement(self):
        objects = {
            "120000": self.fixture.blob(b"protected.txt"),
            "160000": self.base,
        }
        for mode, oid in objects.items():
            with self.subTest(mode=mode):
                head = self.fixture.commit(
                    self.r18, "nonregular file mode", modes={CI_PATH: (mode, oid)}
                )
                self.reject(
                    self.policy(head, rows=[*self.r18_rows, self.ci_row]), self.snapshot(head)
                )

    def test_c2_10_control_character_or_special_character_path(self):
        for name in (b"odd\nname", b"odd name"):
            with self.subTest(name=name):
                head = self.fixture.with_irregular_path(self.r18, name)
                result = self.reject(self.policy(head), self.snapshot(head))
                self.assertEqual(result["status"], "INVALID_CANDIDATE", result)

    def test_c2_11_unknown_change_type(self):
        unknown_row = {**self.ci_row, "status": "X"}
        self.reject(
            self.policy(self.with_ci, rows=[*self.r18_rows, unknown_row]),
            self.snapshot(self.with_ci),
        )
        record = b":100644 100644 " + b"1" * 40 + b" " + b"2" * 40 + b" X\0scripts/ci/source.json\0"
        with patch.object(trusted_preservation, "_git", return_value=record):
            with self.assertRaises(trusted_preservation.Rejected) as error:
                trusted_preservation._changes(self.repo, self.prior, self.r18)
        self.assertIn(error.exception.status, {"INVALID_CANDIDATE", "UNAUTHORIZED"})

    def test_c2_12_untrusted_execution_input(self):
        policy = self.policy(mode="execute_candidate_source")
        self.reject(policy, self.snapshot())

    def test_c2_13_approved_diff_plus_extra(self):
        head = self.fixture.commit(
            self.r18,
            "approved plus extra",
            contents={CI_PATH: self.ci_bytes, "v3lifecycle/unexpected.go": b"unapproved\n"},
        )
        self.reject(
            self.policy(head, rows=[*self.r18_rows, self.ci_row]), self.snapshot(head)
        )

    def test_baseline_probe_does_not_authorize_candidate(self):
        policy = self.policy(self.prior, rows=[], mode="baseline")
        result = evaluate(self.repo, policy, self.snapshot(self.prior), VERSION)
        self.assertEqual(result["status"], "BASELINE_OBSERVED", result)

    def test_ci_change_rejects_wrong_before_blob_hash(self):
        drifted_row = {**self.ci_row, "before_sha256": digest(b"unapproved old bytes\n")}
        result = self.reject(
            self.policy(self.with_ci, rows=[*self.r18_rows, drifted_row]),
            self.snapshot(self.with_ci),
        )
        self.assertEqual(result["status"], "BASELINE_MISMATCH", result)


if __name__ == "__main__":
    unittest.main()
