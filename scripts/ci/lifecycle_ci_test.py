"""Negative tests for the mandatory lifecycle Go JSON event gate."""
import importlib.util
import json
import shutil
import tempfile
import unittest
from pathlib import Path
from unittest import mock

import effectcontract_test_events as EFFECT

SPEC = importlib.util.spec_from_file_location("lifecycle_test_events", Path(__file__).with_name("lifecycle_test_events.py"))
CHECK = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(CHECK)


def complete_events():
    events = [{"Action": "start", "Package": CHECK.MODULE}]
    for root in CHECK.REQUIRED:
        events.extend([
            {"Action": "run", "Package": CHECK.MODULE, "Test": root},
            {"Action": "pass", "Package": CHECK.MODULE, "Test": root},
        ])
    events.append({"Action": "pass", "Package": CHECK.MODULE})
    return events


class LifecycleEventGateTests(unittest.TestCase):
    def test_complete_inventory_passes(self):
        summary = CHECK.verify_events(complete_events(), list(CHECK.REQUIRED))
        self.assertEqual(summary["status"], "PASS")
        self.assertEqual(summary["required_roots"], 24)
        self.assertEqual(summary["skip"], 0)
        self.assertEqual(summary["fail"], 0)

    def test_missing_root_fails(self):
        events = [e for e in complete_events() if e.get("Test") != CHECK.REQUIRED[0]]
        with self.assertRaises(ValueError):
            CHECK.verify_events(events, list(CHECK.REQUIRED))

    def test_skip_any_subtest_fails(self):
        events = complete_events()
        events.insert(-1, {"Action": "skip", "Package": CHECK.MODULE, "Test": CHECK.REQUIRED[0] + "/negative"})
        with self.assertRaises(ValueError):
            CHECK.verify_events(events, list(CHECK.REQUIRED))

    def test_failure_any_package_fails(self):
        events = complete_events()
        events.insert(-1, {"Action": "fail", "Package": CHECK.MODULE + "/consumer", "Test": "TestConsumer"})
        with self.assertRaises(ValueError):
            CHECK.verify_events(events, list(CHECK.REQUIRED))

    def test_duplicate_root_fails(self):
        for action in ("run", "pass"):
            with self.subTest(action=action):
                events = complete_events()
                events.insert(-1, {"Action": action, "Package": CHECK.MODULE, "Test": CHECK.REQUIRED[0]})
                with self.assertRaises(ValueError):
                    CHECK.verify_events(events, list(CHECK.REQUIRED))

    def test_wrong_module_cannot_supply_root(self):
        events = complete_events()
        events[1]["Package"] = "github.com/Kome-Lab/Autostream-Contracts/v3evidence"
        with self.assertRaises(ValueError):
            CHECK.verify_events(events, list(CHECK.REQUIRED))

    def test_root_pass_requires_earlier_run(self):
        events = complete_events()
        events[1], events[2] = events[2], events[1]
        with self.assertRaises(ValueError):
            CHECK.verify_events(events, list(CHECK.REQUIRED))

    def test_required_inventory_cannot_be_reduced(self):
        with self.assertRaises(ValueError):
            CHECK.verify_events(complete_events(), list(CHECK.REQUIRED)[1:])

    def test_package_end_is_required(self):
        with self.assertRaises(ValueError):
            CHECK.verify_events(complete_events()[:-1], list(CHECK.REQUIRED))

    def test_empty_inventory_and_events_fail(self):
        with self.assertRaises(ValueError):
            CHECK.verify_events([], [])

BOUNDARY_SPEC = importlib.util.spec_from_file_location(
    "lifecycle_source_boundary", Path(__file__).with_name("lifecycle_source_boundary.py"))
BOUNDARY = importlib.util.module_from_spec(BOUNDARY_SPEC)
BOUNDARY_SPEC.loader.exec_module(BOUNDARY)


class LifecycleSourceGateTests(unittest.TestCase):
    def assert_source(self, source, valid):
        import tempfile
        with tempfile.TemporaryDirectory(prefix="lifecycle-source-gate-") as directory:
            candidate = Path(directory) / "candidate.go"
            candidate.write_text(source, encoding="utf-8")
            if valid:
                BOUNDARY.check_source(candidate, "v3lifecycle/candidate.go")
            else:
                with self.assertRaises(ValueError):
                    BOUNDARY.check_source(candidate, "v3lifecycle/candidate.go")

    def test_pure_validator_allowed(self):
        self.assert_source('package lifecycle\nimport "strings"\nfunc Valid(s string) bool { return strings.Contains(s,"x") }\n', True)

    def test_provider_database_environment_clock_imports_forbidden(self):
        for imported in ("net/http", "database/sql", "os", "time", "unsafe", "C", "example.test/provider"):
            with self.subTest(imported=imported):
                self.assert_source(f'package lifecycle\nimport "{imported}"\n', False)

    def test_multiline_import_alias_is_checked(self):
        self.assert_source('package lifecycle\nimport (\n backend "database/sql"\n)\n', False)

    def test_secret_and_raw_dto_fields_forbidden(self):
        for field in ("Password", "SessionToken", "MFASecret", "RecoveryCode", "PrivateKey", "RawPayload", "RawAudio", "NotificationBody"):
            with self.subTest(field=field):
                self.assert_source(f"package lifecycle\ntype Value struct {{\n {field} string\n}}\n", False)

    def test_inline_secret_field_forbidden(self):
        self.assert_source("package lifecycle\ntype Value struct { RawPayload []byte }\n", False)

    def test_authority_issuer_forbidden(self):
        for name in ("NewPermit", "MintAuthority", "ConsumeApproval", "IssueRecovery", "QualifySeal"):
            with self.subTest(name=name):
                self.assert_source(f"package lifecycle\nfunc {name}() {{}}\n", False)

    def test_implicit_entry_points_forbidden(self):
        for name in ("init", "main"):
            with self.subTest(name=name):
                self.assert_source(f"package lifecycle\nfunc {name}() {{}}\n", False)

    def test_unknown_repo_changes_forbidden(self):
        self.assertTrue(BOUNDARY.allowed_change("v3lifecycle/validate.go"))
        self.assertTrue(BOUNDARY.allowed_change(".github/workflows/v3-evidence-ci.yml"))
        for path in ("go.mod", "v3evidence/request.go", "scripts/ci/request_api_compat.sh", "internal/production.go"):
            with self.subTest(path=path):
                self.assertFalse(BOUNDARY.allowed_change(path))

    def test_raw_string_imports_forbidden(self):
        quote = chr(96)
        for statement in (f"import {quote}os{quote}", f"import _ {quote}os{quote}",
                          f"import . {quote}os{quote}", f"import (\n backend {quote}os{quote}\n)",
                          f"import ({quote}os{quote})"):
            with self.subTest(statement=statement):
                self.assert_source(f"package lifecycle\n{statement}\n", False)

    def test_comma_declared_secret_fields_forbidden(self):
        for declaration in ("RawPayload, Other []byte", "Other, Password string",
                            "Other, RawAudio, Last []byte", "Other,\n SessionToken string"):
            with self.subTest(declaration=declaration):
                self.assert_source(f"package lifecycle\ntype Value struct {{\n {declaration}\n}}\n", False)

    def test_import_comments_do_not_hide_dependency(self):
        quote = chr(96)
        self.assert_source(f"package lifecycle\nimport (\n /* ) */\n . {quote}os{quote}\n)\n", False)

    def test_comments_and_string_documentation_are_not_fields(self):
        quote = chr(96)
        self.assert_source(f"package lifecycle\n/*\nRawPayload []byte\n*/\nconst Description = {quote}\nPassword string\n{quote}\ntype Value struct {{ Ref string }}\n", True)

    def test_import_words_in_strings_and_comments_are_ignored(self):
        quote = chr(96)
        self.assert_source(f'package lifecycle\n// import "os"\nconst Description = {quote}\nimport "net/http"\n{quote}\n', True)

    def test_escaped_import_spelling_fails_closed(self):
        self.assert_source('package lifecycle\nimport "o\\x73"\n', False)

    def test_pure_alias_and_inline_imports_allowed(self):
        for statement in ('import . "fmt"', 'import alias "strings"', 'import ("bytes"; "encoding/json")'):
            with self.subTest(statement=statement):
                self.assert_source(f"package lifecycle\n{statement}\n", True)


REPO = Path(__file__).resolve().parents[2]
MEDIA_DIR = "v3mediarelease"
MEDIA_MODULE = "github.com/Kome-Lab/Autostream-Contracts/v3mediarelease"
MEDIA_OPENAPI = "openapi/media-release-v1.yaml"
MEDIA_JOB = "v3-media-release-contract-checks"


class MediaReleaseSourceGateTests(unittest.TestCase):
    def test_only_registered_media_paths_are_in_scope(self):
        for path in ("v3mediarelease/types.go", "v3mediarelease/go.mod", MEDIA_OPENAPI):
            with self.subTest(path=path):
                self.assertTrue(BOUNDARY.allowed_change(path))
        for path in ("v3mediarelease2/types.go", "v3mediarelease-old/types.go",
                     "V3MediaRelease/types.go", "v3mediarelease/../v3evidence/request.go",
                     "openapi/media-release-v1.yaml.bak", "openapi/media-release-v1.yml",
                     "openapi/other.yaml", "scripts/ci/mediarelease_misc.py"):
            with self.subTest(path=path):
                self.assertFalse(BOUNDARY.allowed_change(path))

    def check_go(self, text):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "validate.go"
            path.write_text(text, encoding="utf-8")
            BOUNDARY.check_source(path, "v3mediarelease/validate.go")

    def test_media_validator_uses_only_allowed_imports(self):
        self.check_go('package mediarelease\nimport "crypto/sha256"\n')
        self.check_go('package mediarelease\nimport "time"\nvar parse = time.Parse\n')
        for name in ("net/http", "os/exec", "database/sql", "unsafe", "C", "example.test/remote"):
            with self.subTest(name=name), self.assertRaises(ValueError):
                self.check_go(f'package mediarelease\nimport (\n remote "{name}"\n)\n')

    def test_media_predicates_cannot_read_wall_clock(self):
        with self.assertRaises(ValueError):
            self.check_go('package mediarelease\nimport "time"\nfunc sample() time.Time { return time.Now() }\n')

    def test_media_source_rejects_authority_and_executable_entrypoints(self):
        for declaration in ("func IssuePermit() {}", "func (x Model) MintAuthority() {}",
                            "func main() {}", "func init() {}"):
            with self.subTest(declaration=declaration), self.assertRaises(ValueError):
                self.check_go("package mediarelease\n" + declaration)

    def test_media_source_rejects_secret_and_payload_fields(self):
        for name in ("RawPayload", "RawAudio", "SessionToken", "PrivateKey"):
            with self.subTest(field=name), self.assertRaises(ValueError):
                self.check_go("package mediarelease\ntype Input struct { Explicit, " + name + " []byte }\n")

    def test_media_openapi_examples_are_scanned_for_private_content(self):
        for example in ("ghp_" + "Q" * 36, "Z:" + "/Users/" + "fixture/private.key"):
            with self.subTest(example_type=example[:1]), tempfile.TemporaryDirectory() as directory:
                path = Path(directory) / "media-release-v1.yaml"
                path.write_text(json.dumps({"example": example}), encoding="utf-8")
                with self.assertRaises(ValueError):
                    BOUNDARY.check_source(path, MEDIA_OPENAPI)

    def test_new_module_manifest_and_dependencies(self):
        with tempfile.TemporaryDirectory() as directory:
            repo = Path(directory)
            module = repo / MEDIA_DIR
            shutil.copytree(REPO / MEDIA_DIR, module)
            manifest = module / "go.mod"
            original = manifest.read_text(encoding="utf-8")
            BOUNDARY.mediarelease.verify_module(repo, BOUNDARY.check_source)
            for text in (original.replace(MEDIA_MODULE, MEDIA_MODULE + "/unexpected"),
                         original.replace("1.26.5", "1.25.5"),
                         original + "\nrequire example.test/dependency v1.0.0\n",
                         original + "\nreplace example.test/unreviewed => ../external\n"):
                with self.subTest(text=text):
                    self.assertNotEqual(original, text)
                    manifest.write_text(text, encoding="utf-8")
                    with self.assertRaises(ValueError):
                        BOUNDARY.mediarelease.verify_module(repo, BOUNDARY.check_source)
            manifest.write_text(original, encoding="utf-8")
            for unexpected in ("go.sum", "go.work", "payload.exe", "nested/go.mod"):
                with self.subTest(unexpected=unexpected):
                    extra = module / unexpected
                    extra.parent.mkdir(parents=True, exist_ok=True)
                    extra.write_bytes(b"")
                    with self.assertRaises(ValueError):
                        BOUNDARY.mediarelease.verify_module(repo, BOUNDARY.check_source)
                    extra.unlink()

    def test_media_module_refuses_link_even_with_allowed_name(self):
        with tempfile.TemporaryDirectory() as directory:
            repo = Path(directory)
            module = repo / MEDIA_DIR
            shutil.copytree(REPO / MEDIA_DIR, module)
            source = module / "types.go"
            target = repo / "outside.go"
            source.rename(target)
            try:
                source.symlink_to(target)
            except OSError:
                # Some Windows runners lack link creation privileges. Exercise
                # the same detector without weakening the rejection assertion.
                source.write_bytes(target.read_bytes())
                original = Path.is_symlink
                with mock.patch.object(Path, "is_symlink", lambda p: p == source or original(p)):
                    with self.assertRaises(ValueError):
                        BOUNDARY.mediarelease.verify_module(repo, BOUNDARY.check_source)
            else:
                with self.assertRaises(ValueError):
                    BOUNDARY.mediarelease.verify_module(repo, BOUNDARY.check_source)

    def test_pinned_source_rejects_staged_or_worktree_drift_and_git_links(self):
        def check_records(changed=b"", staged=b"", index=b""):
            def read_git(_repo, *args):
                if args[0] == "diff":
                    return staged if "--cached" in args else changed
                if args[0] == "ls-files":
                    return index if "--stage" in args else b""
                self.fail(f"unexpected preservation query: {args}")
            BOUNDARY.mediarelease.verify_pinned_paths(REPO, read_git)

        target = b"v3mediarelease/types.go"
        digest = b"0" * 40
        check_records(changed=target + b"\0", index=b"100644 " + digest + b" 0\t" + target + b"\0")
        for change in ({"changed": b"v3lifecycle/types.go\0"},
                       {"staged": b"v3evidence/request.go\0"},
                       {"staged": b"testdata/characterization/generated/openapi/fingerprints.json\0"},
                       {"changed": b"testdata/characterization/generated/openapi/source-inventory.json\0"},
                       {"changed": b"scripts/characterization/openapi-model.mjs\0"},
                       {"changed": b"pkg/contracts/other_characterization_test.go\0"},
                       {"changed": b"openapi/observability-api.yaml\0"},
                       {"index": b"120000 " + digest + b" 0\t" + target + b"\0"},
                       {"index": b"100644 " + digest + b" 2\t" + target + b"\0"}):
            with self.subTest(change=change), self.assertRaises(ValueError):
                check_records(**change)

    def test_old_and_new_modules_keep_their_validation_jobs(self):
        inventory = BOUNDARY.verify(REPO)["modules"]
        jobs = {r["path"]: r["validation_job"] for r in inventory}
        self.assertEqual(len(jobs), len(inventory))
        self.assertEqual(jobs["v3evidence/go.mod"], "v3-evidence-checks")
        self.assertEqual(jobs["v3lifecycle/go.mod"], "v3-lifecycle-contract-checks")
        self.assertEqual(jobs["v3mediarelease/go.mod"], MEDIA_JOB)
        self.assertIn("unchanged root regression", jobs["go.mod"])


class MediaReleaseCharacterizationGateTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.gate = BOUNDARY.mediarelease
        cls.ledgers = {}
        for path in ("pkg/contracts/openapi_characterization_test.go", "scripts/characterize-contracts.mjs"):
            pinned = BOUNDARY.git(REPO, "show", cls.gate.BASELINE + ":" + path)
            current = (REPO / path).read_bytes().replace(b"\r\n", b"\n")
            cls.ledgers[path] = pinned, current

    def test_both_registries_require_exact_media_extension(self):
        for path, (pinned, current) in self.ledgers.items():
            with self.subTest(registry=path):
                self.gate.check_characterization_delta(path, pinned, current)
                with self.assertRaises(ValueError):
                    self.gate.check_characterization_delta(path, pinned, pinned)

    def test_changed_registry_literals_cannot_replace_an_old_or_new_entrypoint(self):
        for path, (pinned, current) in self.ledgers.items():
            for name in (b"media-release-v1.yaml", b"control-api.yaml"):
                with self.subTest(registry=path, entrypoint=name):
                    self.assertIn(name, current)
                    mutation = current.replace(name, b"unexpected-api.yaml", 1)
                    with self.assertRaises(ValueError):
                        self.gate.check_characterization_delta(path, pinned, mutation)

    def test_public_entrypoint_set_requires_all_four_originals_and_only_one_addition(self):
        expected = ("control-api.yaml", "discord-bot-api.yaml", "encoder-recorder-api.yaml",
                    "observability-api.yaml", "media-release-v1.yaml")
        with tempfile.TemporaryDirectory() as directory:
            repo = Path(directory)
            api_dir = repo / "openapi"
            api_dir.mkdir()
            for name in expected:
                (api_dir / name).touch()
            self.gate.check_entrypoints(repo)
            for name in expected:
                entrypoint = api_dir / name
                entrypoint.unlink()
                with self.subTest(missing=name), self.assertRaises(ValueError):
                    self.gate.check_entrypoints(repo)
                entrypoint.touch()
            for name in ("unregistered.yaml", "unregistered.yml"):
                extra = api_dir / name
                extra.touch()
                with self.subTest(extra=name), self.assertRaises(ValueError):
                    self.gate.check_entrypoints(repo)
                extra.unlink()

    def test_unrelated_edit_in_scoped_characterization_source_is_rejected(self):
        for path, (pinned, current) in self.ledgers.items():
            with self.subTest(registry=path), self.assertRaises(ValueError):
                self.gate.check_characterization_delta(path, pinned, current + b"\n// unrelated change\n")


class MediaReleaseWorkflowGateTests(unittest.TestCase):
    def setUp(self):
        baseline = BOUNDARY.mediarelease.R19_WORKFLOW_BASELINE
        self.workflow = BOUNDARY.git(REPO, "show", baseline + ":" + BOUNDARY.WORKFLOW)
        self.header = ("  " + MEDIA_JOB + ":").encode("ascii")
        self.assertEqual(self.workflow.count(b"\n" + self.header + b"\n"), 1)
        self.old, _, self.job_body = self.workflow.partition(b"\n" + self.header + b"\n")
        self.old += b"\n"

    def check(self, workflow):
        return BOUNDARY.mediarelease.check_workflow(REPO, workflow)

    def test_complete_job_is_accepted(self):
        self.check(self.workflow)

    def test_missing_duplicate_or_commented_job_rejected(self):
        for workflow in (self.old,
                         self.workflow + b"\n" + self.header + b"\n" + self.job_body,
                         self.old + b"  # " + self.header.strip() + b"\n" + self.job_body):
            with self.subTest(bytes=len(workflow)), self.assertRaises(ValueError):
                self.check(workflow)

    def test_new_job_cannot_be_disabled_or_retargeted(self):
        for body in (b"    if: false\n" + self.job_body,
                     self.job_body.replace(b"working-directory: v3mediarelease",
                                           b"working-directory: v3lifecycle"),
                     self.job_body.replace(b"1.26.5", b"1.25.5")):
            self.assertNotEqual(body, self.job_body)
            with self.subTest(body_prefix=body[:32]), self.assertRaises(ValueError):
                self.check(self.old + self.header + b"\n" + body)

    def test_older_jobs_cannot_be_substituted(self):
        for label in (b"  v3-evidence-checks:", b"  v3-lifecycle-contract-checks:"):
            with self.subTest(label=label), self.assertRaises(ValueError):
                self.check(self.workflow.replace(label, label.replace(b"checks", b"removed")))


class MediaReleaseOpenAPIGateTests(unittest.TestCase):
    def check_mutation(self, mutate):
        document = json.loads((REPO / MEDIA_OPENAPI).read_bytes())
        mutate(document)
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "media-release-v1.yaml"
            path.write_text(json.dumps(document), encoding="utf-8")
            with self.assertRaises(ValueError):
                BOUNDARY.mediarelease.check_openapi(path)

    def test_published_contract_parses(self):
        BOUNDARY.mediarelease.check_openapi(REPO / MEDIA_OPENAPI)

    def test_unsupported_api_and_family_tuples_are_rejected(self):
        self.check_mutation(lambda d: d.update(openapi="2.0"))
        for key, value in (("family", "LegacyLifecycle"), ("wire_version", "2"),
                           ("profile_id", "FUTURE_PROFILE"), ("profile_revision", 1),
                           ("encoding_id", "UNREVIEWED")):
            with self.subTest(key=key):
                self.check_mutation(lambda d: d["x-autostream-contract"].update({key: value}))

    def test_required_record_schemas_cannot_be_removed(self):
        for name in ("CPAdmissionProof", "WorkerNonMediaBinding", "AppliedCoverProof",
                     "ReleasePermit", "OneTimeConsumption", "ReleaseReceipt"):
            with self.subTest(schema=name):
                self.check_mutation(lambda d: d["components"]["schemas"].pop(name))

    def test_missing_operation_and_dangling_refs_are_rejected(self):
        self.check_mutation(lambda d: d["paths"].pop(next(iter(d["paths"]))))
        self.check_mutation(lambda d: d["components"]["schemas"].update(
            ReleasePermit={"$ref": "#/components/schemas/UnknownPermit"}))
        self.check_mutation(lambda d: d["paths"]["/opens"]["post"]["requestBody"]["content"]
                            ["application/json"].update(schema={"$ref": "#/components/schemas/ReleaseReceipt"}))
        self.check_mutation(lambda d: d["paths"]["/records/inspect"]["post"].update(security=[]))

    def test_open_envelope_and_wrong_discriminator_are_rejected(self):
        self.check_mutation(lambda d: d["components"]["schemas"]["OneTimeConsumption"].update(
            additionalProperties=True))
        self.check_mutation(lambda d: d["components"]["schemas"]["ReleasePermitIdentity"]
                            ["properties"]["cc"].update(const="CC14"))
        self.check_mutation(lambda d: d["components"]["schemas"]["ReleaseReceipt"]["required"]
                            .remove("record_digest"))
        self.check_mutation(lambda d: d["components"]["schemas"]["WorkerNonMediaBindingIdentity"]
                            ["required"].remove("worker_generation"))
        self.check_mutation(lambda d: d["components"]["schemas"]["ReleasePermitIdentity"]
                            ["required"].remove("expected_slot_revision"))

    def test_duplicate_json_member_is_rejected(self):
        original = (REPO / MEDIA_OPENAPI).read_text(encoding="utf-8").lstrip()
        self.assertTrue(original.startswith("{"))
        duplicate = '{"openapi":"3.1.0",' + original[1:]
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "media-release-v1.yaml"
            path.write_text(duplicate, encoding="utf-8")
            with self.assertRaises(ValueError):
                BOUNDARY.mediarelease.check_openapi(path)


class MediaReleaseEventGateTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        spec = importlib.util.spec_from_file_location(
            "mediarelease_test_events", Path(__file__).with_name("mediarelease_test_events.py"))
        cls.gate = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(cls.gate)
        cls.inventory = (REPO / MEDIA_DIR / "testdata" / "required-roots.txt").read_text(
            encoding="utf-8").splitlines()

    def complete(self):
        children = self.gate.REQUIRED_CHILDREN
        events = [{"Action": "start", "Package": MEDIA_MODULE}]
        def emit_test(name):
            events.append({"Action": "run", "Package": MEDIA_MODULE, "Test": name})
            direct_children = {child[len(name) + 1:].split("/", 1)[0]
                               for child in children if child.startswith(name + "/")}
            for child in sorted(direct_children):
                emit_test(name + "/" + child)
            events.append({"Action": "pass", "Package": MEDIA_MODULE, "Test": name})
        for name in self.inventory:
            emit_test(name)
        events.append({"Action": "pass", "Package": MEDIA_MODULE})
        return events

    def test_complete_media_inventory_passes(self):
        self.assertEqual(self.inventory, list(self.gate.REQUIRED))
        self.assertTrue(self.gate.REQUIRED_CHILDREN)
        summary = self.gate.verify_events(self.complete(), self.inventory)
        self.assertEqual(summary["required_roots"], len(self.inventory))
        self.assertEqual((summary["skip"], summary["fail"]), (0, 0))

    def test_missing_root_or_child_and_shortened_inventory_fail(self):
        for test in (self.inventory[0], self.gate.REQUIRED_CHILDREN[0]):
            with self.subTest(test=test), self.assertRaises(ValueError):
                self.gate.verify_events([event for event in self.complete() if event.get("Test") != test],
                                        self.inventory)
        with self.assertRaises(ValueError):
            self.gate.verify_events(self.complete(), self.inventory[:-1])

    def test_duplicate_root_and_reversed_child_lifecycle_fail(self):
        for event_action in ("run", "pass"):
            events = self.complete()
            index = next(i for i, e in enumerate(events)
                         if e.get("Test") == self.inventory[0] and e["Action"] == event_action)
            events.insert(index, dict(events[index]))
            with self.subTest(action=event_action), self.assertRaises(ValueError):
                self.gate.verify_events(events, self.inventory)
        events = self.complete()
        leaf = self.gate.REQUIRED_CHILDREN[0]
        run, passed = [i for i, e in enumerate(events) if e.get("Test") == leaf]
        events[run], events[passed] = events[passed], events[run]
        with self.assertRaises(ValueError):
            self.gate.verify_events(events, self.inventory)

    def test_skip_or_fail_is_never_accepted(self):
        for action in ("skip", "fail"):
            events = self.complete()
            next(e for e in events if e.get("Test") == self.gate.REQUIRED_CHILDREN[0]
                 and e["Action"] == "pass")["Action"] = action
            with self.subTest(action=action), self.assertRaises(ValueError):
                self.gate.verify_events(events, self.inventory)

    def test_module_and_package_execution_boundaries(self):
        events = self.complete()
        events[1]["Package"] = CHECK.MODULE
        early_pass = self.complete()
        early_pass.insert(2, early_pass.pop())
        for malformed in (events, early_pass, self.complete()[:-1]):
            with self.subTest(length=len(malformed)), self.assertRaises(ValueError):
                self.gate.verify_events(malformed, self.inventory)

    def test_duplicate_json_event_members_are_rejected(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "events.json"
            path.write_text('{"Action":"skip","Action":"pass","Package":"test"}\n', encoding="utf-8")
            with self.assertRaises(ValueError):
                self.gate.read_events(path)


class EffectcontractPreservationGateTests(unittest.TestCase):
    def test_wrapped_policy_preserves_existing_jobs_and_requires_the_exact_new_job(self):
        gate = BOUNDARY.mediarelease
        previous = BOUNDARY.git(REPO, "show", gate.R19_WORKFLOW_BASELINE + ":" + BOUNDARY.WORKFLOW)
        workflow = (REPO / BOUNDARY.WORKFLOW).read_bytes().replace(b"\r\n", b"\n")
        gate.check_r19_workflow(REPO, workflow, BOUNDARY.git)
        changed_job = workflow.replace(b"go-version: '1.26.11'", b"go-version: '1.26.10'")
        changed_previous = workflow.replace(b"  v3-evidence-checks:", b"  v3-evidence-other:")
        for change in (previous, changed_job, changed_previous):
            self.assertNotEqual(change, workflow)
            with self.subTest(bytes=len(change)), self.assertRaises(ValueError):
                gate.check_r19_workflow(REPO, change, BOUNDARY.git)

    def test_same_r18_path_cannot_supply_different_bytes(self):
        gate = BOUNDARY.mediarelease
        path = "v3lifecycle/effectcontract/identity.go"
        gate.verify_r19_paths(REPO, BOUNDARY.git)

        def changed_blob(repo, *args):
            data = BOUNDARY.git(repo, *args)
            return data + b"\n" if args == ("show", ":" + path) else data

        with self.assertRaisesRegex(ValueError, "R18 source hash changed"):
            gate.verify_r19_paths(REPO, changed_blob)



    def test_r19_policy_identifier_has_the_trusted_shape(self):
        gate = BOUNDARY.mediarelease
        self.assertEqual(gate.R19_POLICY_VERSION, "r19-r1-2")
        self.assertLessEqual(len(gate.R19_POLICY_VERSION), 32)
        self.assertIsNotNone(gate.R19_POLICY_VERSION_PATTERN.fullmatch(gate.R19_POLICY_VERSION))
        for invalid in ("r19-r1/2", "R19-r1-2", "-r19-r1-2", "r" * 33):
            with self.subTest(version=invalid):
                self.assertIsNone(gate.R19_POLICY_VERSION_PATTERN.fullmatch(invalid))

    def test_r19_ci_addition_pins_fail_closed(self):
        gate = BOUNDARY.mediarelease
        checker = "scripts/ci/effectcontract_test_events.py"
        inventory = "scripts/ci/effectcontract-required-tests.json"
        baseline = {name: (REPO / name).read_bytes()
                    for name in gate.R18_SOURCE_HASHES.keys() | gate.R19_CI_ADDITION_HASHES.keys()}
        with tempfile.TemporaryDirectory() as directory:
            repo = Path(directory)
            indexed = dict(baseline)
            moved = "scripts/ci/effectcontract-renamed.json"

            def restore():
                for name, data in baseline.items():
                    path = repo / name
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_bytes(data)
                (repo / moved).unlink(missing_ok=True)
                indexed.clear()
                indexed.update(baseline)

            def run_gate(mode="100644", changed=()):
                def git(repo, *args):
                    if args[0] == "diff":
                        self.assertIn("--no-renames", args)
                        return b"".join(name.encode() + b"\0" for name in changed)
                    if args[:2] == ("ls-files", "--others"):
                        return b""
                    if args[:2] == ("ls-files", "--stage"):
                        return b"".join(
                            f"{mode if name == checker else '100644'} {'a' * 40} 0\t{name}\0".encode()
                            for name in indexed
                        )
                    self.assertEqual(args[0], "show")
                    name = args[1].removeprefix(":")
                    if name not in indexed:
                        raise ValueError("file missing from fixture index")
                    return indexed[name]

                gate.verify_r19_paths(repo, git)

            restore()
            run_gate()
            for name in (checker, inventory):
                for location in ("both", "index", "working tree"):
                    with self.subTest(name=name, location=location):
                        restore()
                        changed = bytes((baseline[name][0] ^ 1,)) + baseline[name][1:]
                        self.assertEqual(sum(x != y for x, y in zip(changed, baseline[name])), 1)
                        if location != "index":
                            (repo / name).write_bytes(changed)
                        if location != "working tree":
                            indexed[name] = changed
                        with self.assertRaisesRegex(ValueError, "R19 CI addition hash changed"):
                            run_gate()

            restore()
            with self.assertRaisesRegex(ValueError, "unexpected index mode/stage"):
                run_gate(mode="100755")
            (repo / checker).unlink()
            with self.assertRaisesRegex(ValueError, "regular file required"):
                run_gate()
            restore()
            indexed.pop(checker)
            with self.assertRaisesRegex(ValueError, "file missing from fixture index"):
                run_gate()
            restore()
            (repo / inventory).rename(repo / moved)
            with self.assertRaisesRegex(ValueError, "outside extension"):
                run_gate(changed=(inventory, moved))
            restore()
            (repo / moved).write_bytes(b"{}")
            with self.assertRaisesRegex(ValueError, "outside extension"):
                run_gate(changed=(moved,))
            for attribute in ("is_symlink", "is_junction"):
                with self.subTest(link=attribute):
                    original = getattr(Path, attribute)
                    with mock.patch.object(Path, attribute, lambda p: p == repo / checker or original(p)):
                        with self.assertRaisesRegex(ValueError, "link forbidden"):
                            run_gate()

    def test_r18_test_ast_allows_only_the_reviewed_r19_delta(self):
        import ast

        gate = BOUNDARY.mediarelease
        target = "scripts/ci/lifecycle_ci_test.py"
        old = BOUNDARY.git(REPO, "show", gate.R18_CI_TEST_BASELINE + ":" + target)
        approved = Path(__file__).read_bytes()
        gate.check_legacy_test_ast(old, approved)
        parsed = ast.parse(approved)
        self.assertEqual([node.name for node in parsed.body[-3:-1]],
                         list(gate.R19_TEST_CLASSES))

        for label, old_text, new_text in (
            ("R18 import removal", b"import shutil\n", b""),
            ("R18 import change", b"import shutil\n", b"import shutil as files\n"),
            ("unknown import", b"import tempfile\n", b"import tempfile\nimport collections\n"),
            ("module statement", b"import tempfile\n", b"import tempfile\nvalue = 1\n"),
            ("unknown class addition", b"\nclass EffectcontractPreservationGateTests(",
             b"\nclass ExtraGateTests(unittest.TestCase): pass\n\nclass EffectcontractPreservationGateTests("),
            ("unknown class replacement", b'\nclass EffectcontractEventGateTests(', b'\nclass ExtraGateTests('),
            ("existing method change", b"def test_complete_media_inventory_passes(self):",
             b"def test_changed_media_inventory_passes(self):"),
            ("unrelated setUp change", b"baseline = BOUNDARY.mediarelease.R19_WORKFLOW_BASELINE",
             b"baseline = BOUNDARY.mediarelease.BASELINE"),
            ("unexpected executable addition", b'\nclass EffectcontractEventGateTests(unittest.TestCase):',
             b'\nclass EffectcontractEventGateTests(unittest.TestCase):\n    body_value = 1'),
        ):
            with self.subTest(mutation=label):
                candidate = approved.replace(old_text, new_text, 1)
                self.assertNotEqual(candidate, approved)
                with self.assertRaises(ValueError):
                    gate.check_legacy_test_ast(old, candidate)

        for kind, name in ((ast.ClassDef, "MediaReleaseWorkflowGateTests"),
                           (ast.FunctionDef, "complete_events")):
            with self.subTest(removed=name):
                changed = ast.parse(approved)
                index = next(i for i, node in enumerate(changed.body)
                             if isinstance(node, kind) and node.name == name)
                del changed.body[index]
                with self.assertRaises(ValueError):
                    gate.check_legacy_test_ast(old, ast.unparse(changed).encode())

        changed = ast.parse(approved)
        workflow = next(node for node in changed.body if isinstance(node, ast.ClassDef)
                        and node.name == "MediaReleaseWorkflowGateTests")
        workflow.body[1], workflow.body[2] = workflow.body[2], workflow.body[1]
        with self.assertRaisesRegex(ValueError, "R18 CI test AST differs"):
            gate.check_legacy_test_ast(old, ast.unparse(changed).encode())

    def test_unapproved_r18_test_index_cannot_hide_behind_approved_worktree(self):
        gate = BOUNDARY.mediarelease
        path = "scripts/ci/lifecycle_ci_test.py"

        def indexed(repo, *args):
            data = BOUNDARY.git(repo, *args)
            if args == ("show", ":" + path):
                return data.replace(b"import shutil\n", b"import shutil as files\n", 1)
            return data

        gate.check_legacy_tests(REPO, BOUNDARY.git)
        with self.assertRaisesRegex(ValueError, "R18 CI test AST differs"):
            gate.check_legacy_tests(REPO, indexed)


class EffectcontractEventGateTests(unittest.TestCase):
    def setUp(self):
        self.inventory = json.loads(Path(__file__).with_name("effectcontract-required-tests.json").read_text(
            encoding="utf-8"
        ))
        self.events = [{"Action": "start", "Package": EFFECT.PACKAGE}]
        for action, names in (("run", self.inventory["tests"]), ("pass", reversed(self.inventory["tests"]))):
            self.events.extend({"Action": action, "Package": EFFECT.PACKAGE, "Test": name} for name in names)
        self.events.append({"Action": "pass", "Package": EFFECT.PACKAGE})

    def test_complete_effectcontract_execution_is_required(self):
        summary = EFFECT.verify_events(self.events, self.inventory)
        self.assertEqual(
            {name: summary[name] for name in ("cases", "contrasts", "contrast_leaves", "named", "leaves")},
            {"cases": 118, "contrasts": 47, "contrast_leaves": 48, "named": 387, "leaves": 318},
        )
        self.assertEqual(summary["pass"], 318)

    def test_missing_duplicate_failed_skipped_or_substituted_contrast_is_rejected(self):
        contrast = self.inventory["contrasts"][0]["paths"][0]
        index = next(i for i, e in enumerate(self.events) if e.get("Test") == contrast and e["Action"] == "pass")
        previous, result, remaining = self.events[:index], self.events[index], self.events[index + 1:]
        for replacement in ([], [result, result], [dict(result, Action="fail")],
                            [dict(result, Action="skip")], [dict(result, Package=CHECK.MODULE)]):
            with self.subTest(replacement=replacement), self.assertRaises(ValueError):
                EFFECT.verify_events(previous + replacement + remaining, self.inventory)



    def test_each_contrast_identity_is_fixed_without_reclassifying_event_results(self):
        gate = BOUNDARY.mediarelease
        path = "scripts/ci/effectcontract-required-tests.json"
        approved = (REPO / path).read_bytes()
        self.assertEqual((json.dumps(self.inventory, indent=2) + "\n").encode(), approved)
        baseline = EFFECT.verify_events(self.events, self.inventory)
        gate.verify_r19_paths(REPO, BOUNDARY.git)

        alternate = "TestContractFixtures/C1-19/bridge-variants/"
        checked = 0
        for index, original in enumerate(self.inventory["contrasts"]):
            with self.subTest(case=original["case"], contrast=original["contrast"]):
                records = self.inventory["contrasts"].copy()
                records[index] = {"case": "C1-19", "contrast": "bridge-variants",
                                  "paths": [alternate + leaf for leaf in ("before", "crossing")]
                                  [:len(original["paths"])]}
                variant = dict(self.inventory, contrasts=records)
                raw = (json.dumps(variant, indent=2) + "\n").encode()
                self.assertNotEqual(raw, approved)
                self.assertEqual(EFFECT.verify_events(self.events, variant), baseline)

                def staged(repo, *args):
                    if args == ("show", ":" + path):
                        return raw
                    return BOUNDARY.git(repo, *args)

                with self.assertRaisesRegex(ValueError, "R19 CI addition hash changed"):
                    gate.verify_r19_paths(REPO, staged)
                checked += 1
        self.assertEqual(checked, 47)


if __name__ == "__main__":
    unittest.main()
