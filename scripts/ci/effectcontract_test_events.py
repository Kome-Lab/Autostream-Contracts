"""Require native Go JSON execution of every accepted Effectcontract fixture."""

from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path

from lifecycle_test_events import MODULE, read_events, unique_object


PACKAGE = MODULE + "/effectcontract"
ROOT = "TestContractFixtures"
CASE_IDS = frozenset(
    f"{family}-{number:02d}"
    for family, count in (("IF", 28), ("RQ", 28), ("UH", 26), ("C1", 36))
    for number in range(1, count + 1)
)


def inventory_names(inventory: dict) -> tuple[set[str], set[str]]:
    if not isinstance(inventory, dict) or inventory.keys() != {"tests", "cases", "contrasts"}:
        raise ValueError("invalid Effectcontract inventory fields")
    names = inventory["tests"]
    if not isinstance(names, list) or any(
        not isinstance(name, str) or not name.isprintable()
        or not (name == ROOT or name.startswith(ROOT + "/"))
        or any(not component for component in name.split("/")) for name in names
    ):
        raise ValueError("invalid Effectcontract test name")
    tests = set(names)
    if len(names) != 387 or names != sorted(tests) or ROOT not in tests:
        raise ValueError("expected 387 distinct, sorted names with the fixture root")

    # A slash introduced by t.Run can create a path segment that emits no Go
    # test event of its own. Count only ancestors that occur in the inventory.
    parents = set()
    for name in names:
        parts = name.split("/")
        parents.update("/".join(parts[:depth]) for depth in range(1, len(parts)))
    leaves = tests - parents
    if len(leaves) != 318:
        raise ValueError("expected 318 Effectcontract leaf names")

    cases = inventory["cases"]
    if not isinstance(cases, dict) or cases.keys() != CASE_IDS or any(
        path != f"{ROOT}/{case}" or path not in tests for case, path in cases.items()
    ):
        raise ValueError("Effectcontract case inventory does not cover all 118 case IDs")

    contrasts = inventory["contrasts"]
    if not isinstance(contrasts, list) or len(contrasts) != 47:
        raise ValueError("expected 47 original contrasts")
    contrast_keys = set()
    contrast_leaves = []
    for record in contrasts:
        if not isinstance(record, dict) or record.keys() != {"case", "contrast", "paths"}:
            raise ValueError("invalid Effectcontract contrast fields")
        case, contrast, paths = record["case"], record["contrast"], record["paths"]
        if not isinstance(case, str) or case not in CASE_IDS or not isinstance(contrast, str) or not contrast:
            raise ValueError("invalid Effectcontract contrast identity")
        if (case, contrast) in contrast_keys:
            raise ValueError("duplicate Effectcontract contrast identity")
        contrast_keys.add((case, contrast))
        prefix = cases[case] + "/" + contrast
        if not isinstance(paths, list) or not paths or any(
            not isinstance(path, str) or path not in leaves
            or not (path == prefix or path.startswith(prefix + "/")) for path in paths
        ):
            raise ValueError("original contrast does not identify its accepted leaf tests")
        contrast_leaves.extend(paths)
    if len(contrast_leaves) != 48 or len(set(contrast_leaves)) != 48:
        raise ValueError("expected 48 distinct leaves for the original contrasts")
    return tests, leaves


def verify_events(events: list[dict], inventory: dict) -> dict:
    tests, leaves = inventory_names(inventory)
    started = False
    finished = False
    runs: set[str] = set()
    passes: set[str] = set()
    paused: set[str] = set()

    for index, event in enumerate(events, 1):
        if not isinstance(event, dict) or event.get("Package") != PACKAGE:
            raise ValueError(f"event {index}: unexpected package")
        action, name = event.get("Action"), event.get("Test")
        has_test = "Test" in event
        if has_test and (not isinstance(name, str) or name not in tests):
            raise ValueError(f"event {index}: test name outside the accepted inventory")
        if finished:
            raise ValueError(f"event {index}: event after package pass")
        if not started:
            if action != "start" or has_test:
                raise ValueError(f"event {index}: expected package start")
            started = True
            continue
        if action == "pass" and not has_test:
            if passes != tests:
                raise ValueError(f"event {index}: package pass before all tests passed")
            finished = True
            continue
        if action == "output" and isinstance(event.get("Output"), str):
            continue
        if not has_test or action not in ("run", "pass", "pause", "cont"):
            raise ValueError(f"event {index}: invalid action, test failure or skip")
        if action == "run":
            if name in runs:
                raise ValueError(f"event {index}: duplicate test run")
            runs.add(name)
        elif name not in runs or name in passes:
            raise ValueError(f"event {index}: test action outside its execution")
        elif action == "pass" and name not in paused:
            passes.add(name)
        elif action == "pause" and name not in paused:
            paused.add(name)
        elif action == "cont" and name in paused:
            paused.remove(name)
        else:
            raise ValueError(f"event {index}: invalid paused test state")

    if not finished:
        raise ValueError("missing successful package completion")
    return {
        "status": "PASS", "package": PACKAGE,
        "cases": len(inventory["cases"]), "contrasts": len(inventory["contrasts"]),
        "contrast_leaves": sum(len(record["paths"]) for record in inventory["contrasts"]),
        "named": len(passes), "leaves": len(leaves), "pass": len(leaves), "fail": 0, "skip": 0,
    }


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("events", type=Path)
    parser.add_argument("inventory", type=Path)
    args = parser.parse_args()
    try:
        inventory = json.loads(args.inventory.read_text(encoding="utf-8"), object_pairs_hook=unique_object)
        summary = verify_events(read_events(args.events), inventory)
    except (OSError, ValueError) as error:
        print(f"Effectcontract event gate: {error}", file=sys.stderr)
        return 1
    print(json.dumps(summary, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
