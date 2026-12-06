"""Tests for provenance and snapshot checks at the trusted workflow entry point."""

import os
import subprocess
import unittest
from pathlib import Path
from unittest.mock import patch

import trusted_preservation_workflow as trusted


class WorkflowBoundaryTests(unittest.TestCase):
    def setUp(self):
        self.repo = Path(__file__).resolve().parents[2]
        self.head = "d395f0e0e16bd60f858bd9df07d13d7de4f1b87d"
        self.base = "2235c0da353922f322d4b02d824a51e07400027a"
        self.tree = "682abcc66835b8cee9126f62f426e9cdd25644bd"
        self.environment = {
            "POLICY_VERSION": "r18-v1",
            "EXPECTED_HEAD": self.head,
            "EXPECTED_BASE": self.base,
            "EXPECTED_TREE": self.tree,
        }
        self.snapshot = {
            "repository": trusted.REPOSITORY, "repository_id": trusted.REPOSITORY_ID,
            "pr_number": trusted.PR_NUMBER, "head_ref": trusted.FEATURE, "base_ref": trusted.BASE,
            "head": self.head, "base": self.base, "open": True,
        }

    def test_same_display_name_from_feature_is_refused(self):
        environment = {
            "GITHUB_EVENT_NAME": "workflow_dispatch", "GITHUB_REF": "refs/heads/main",
            "GITHUB_REPOSITORY": trusted.REPOSITORY, "GITHUB_REPOSITORY_ID": str(trusted.REPOSITORY_ID),
            "GITHUB_WORKFLOW": "Trusted Contracts Preservation",
            "GITHUB_WORKFLOW_REF": f"{trusted.REPOSITORY}/{trusted.WORKFLOW}@refs/heads/{trusted.FEATURE}",
        }
        with patch.dict(os.environ, environment, clear=True), patch.object(trusted, "git") as git:
            with self.assertRaisesRegex(trusted.Blocked, "unapproved workflow context"):
                trusted.verify_context(self.repo)
            git.assert_not_called()

    def test_old_head_and_old_base_cannot_be_reused(self):
        for key in ("head", "base"):
            with self.subTest(key=key), patch.dict(os.environ, self.environment, clear=True):
                with patch.object(trusted, "verify_context", return_value={}), patch.object(
                    trusted, "snapshot", return_value={**self.snapshot, key: "0" * 40}
                ), patch.object(trusted, "git") as git:
                    with self.assertRaisesRegex(trusted.Blocked, "requested PR snapshot"):
                        trusted.run(self.repo)
                    git.assert_not_called()

    def test_unapproved_oid_is_rejected_before_remote_read(self):
        with patch.dict(os.environ, {**self.environment, "EXPECTED_HEAD": "0" * 40}, clear=True):
            with patch.object(trusted, "verify_context", return_value={}), patch.object(
                trusted, "snapshot"
            ) as snapshot, patch.object(trusted, "git") as git:
                with self.assertRaisesRegex(trusted.Blocked, "approved policy"):
                    trusted.run(self.repo)
                snapshot.assert_not_called()
                git.assert_not_called()

    def test_unsupported_input_is_data_and_stops_before_remote_read(self):
        for key, inert_value in (("POLICY_VERSION", "inert fixture; extra data"), ("EXPECTED_HEAD", "inert path arg")):
            with self.subTest(key=key), patch.dict(os.environ, {**self.environment, key: inert_value}, clear=True):
                with patch.object(trusted, "verify_context", return_value={}), patch.object(
                    trusted, "snapshot"
                ) as snapshot, patch.object(trusted, "git") as git, patch.object(trusted, "evaluate") as evaluate:
                    with self.assertRaises(trusted.Blocked):
                        trusted.run(self.repo)
                    snapshot.assert_not_called()
                    git.assert_not_called()
                    evaluate.assert_not_called()

    def test_candidate_read_uses_two_approved_objects_and_rechecks_after_evaluation(self):
        calls = []

        def git(repo, *args):
            self.assertEqual(repo, self.repo)
            calls.append(args)
            if args[0] == "fetch":
                return ""
            self.assertEqual(args, ("rev-parse", "--verify", "FETCH_HEAD^{commit}"))
            return self.head if len(calls) == 2 else self.base

        with patch.dict(os.environ, self.environment, clear=True), patch.object(
            trusted, "verify_context", return_value={}
        ), patch.object(
            trusted, "snapshot", side_effect=[self.snapshot, {**self.snapshot, "open": False}]
        ), patch.object(trusted, "evaluate", return_value={"status": "AUTHORIZED"}), patch.object(
            trusted, "git", side_effect=git
        ):
            with self.assertRaisesRegex(trusted.Blocked, "changed during evaluation"):
                trusted.run(self.repo)
        for invocation, oid in zip(calls[::2], (self.head, self.base), strict=True):
            self.assertEqual(invocation, (
                "fetch", "--quiet", "--depth=32", "--no-tags", "--no-recurse-submodules",
                trusted.CLONE_URL, oid,
            ))

    def test_git_child_does_not_receive_api_token(self):
        with patch.dict(os.environ, {"GH_TOKEN": "inert-fixture", "GITHUB_TOKEN": "inert-fixture"}):
            with patch.object(trusted.subprocess, "run", return_value=subprocess.CompletedProcess(
                [], 0, b"0123\n", b""
            )) as run:
                self.assertEqual(trusted.git(self.repo, "rev-parse", "HEAD"), "0123")
        self.assertNotIn("GH_TOKEN", run.call_args.kwargs["env"])
        self.assertNotIn("GITHUB_TOKEN", run.call_args.kwargs["env"])


if __name__ == "__main__":
    unittest.main()
