"""Score structured expectations against captured Core artifacts, without I/O to services.

This evaluator cannot attest database origin, human review, semantic truth, or
production acceptance. It deliberately has no PASS switch for those claims.
"""
from __future__ import annotations

import argparse
from collections import Counter
import hashlib
import json
from pathlib import Path
import sys

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT))
from scripts.dreamecho_contracts import read_json

COUNT_NAMES = (
    "expectedGroups", "matchedGroups", "partialGroups", "expectedFacts", "matchedFacts",
    "observedFacts", "unexpectedSubjectKinds", "unlistedSources", "forbiddenSources", "wrongView",
)


def bounded_document(path: Path, maximum: int) -> tuple[dict, str]:
    # Check both sides of the read; a concurrent file replacement cannot bypass
    # the payload bound. Duplicate/nonfinite keys use the shared strict reader.
    if path.stat().st_size > maximum:
        raise ValueError("evaluation input byte budget exceeded")
    raw = path.read_bytes()
    if len(raw) > maximum:
        raise ValueError("evaluation input byte budget exceeded")
    def unique(pairs):
        result = {}
        for key, value in pairs:
            if key in result:
                raise ValueError("duplicate evaluation key")
            result[key] = value
        return result
    value = json.loads(raw, object_pairs_hook=unique,
                       parse_constant=lambda _: (_ for _ in ()).throw(ValueError("nonfinite number")))
    nodes = 0
    stack = [(value, 0)]
    while stack:
        item, depth = stack.pop()
        nodes += 1
        if nodes > 250000 or depth > 64:
            raise ValueError("evaluation structural budget exceeded")
        if isinstance(item, dict):
            stack.extend((child, depth + 1) for child in item.values())
        elif isinstance(item, list):
            stack.extend((child, depth + 1) for child in item)
    if not isinstance(value, dict):
        raise ValueError("evaluation document must be an object")
    return value, "sha256:" + hashlib.sha256(raw).hexdigest()


def validate(definitions: dict, name: str, data: dict) -> None:
    from jsonschema import Draft202012Validator, FormatChecker
    validator = Draft202012Validator({"$ref": "#/$defs/" + name, "$defs": definitions},
                                     format_checker=FormatChecker())
    if next(validator.iter_errors(data), None) is not None:
        # Do not print a private input, rejected fact, prompt, or schema repr.
        raise ValueError("invalid " + name)


def _semantic_json(value) -> str:
    # Typed structural equality, never substring matching or a model's score.
    return json.dumps(value, ensure_ascii=False, sort_keys=True, separators=(",", ":"), allow_nan=False)


def _source_ids(data) -> set[str]:
    found = set()
    stack = [data]
    while stack:
        item = stack.pop()
        if isinstance(item, dict):
            if isinstance(item.get("sourceId"), str):
                found.add(item["sourceId"])
            stack.extend(item.values())
        elif isinstance(item, list):
            stack.extend(item)
    return found


def _profile_facts(data: dict) -> list[dict]:
    if data.get("kind") in ("user_preference", "player_persona", "character_perspective"):
        return data["facts"]
    # The same fact may occur in both the L4 record and profile slice. It is one
    # fact, and duplicate projections must not improve recall or evidence weight.
    values = list(data.get("profileSlice", {}).get("facts", []))
    values.extend(record["fact"] for record in data.get("memoryRecords", []) if "fact" in record)
    distinct = {}
    for fact in values:
        key = (fact["factId"], fact["revision"])
        if key in distinct and _semantic_json(distinct[key]) != _semantic_json(fact):
            raise ValueError("inconsistent duplicate fact in capture")
        distinct[key] = fact
    return list(distinct.values())


def evaluate_case(case: dict, data: dict) -> dict:
    counts = dict.fromkeys(COUNT_NAMES, 0)
    actual_kind = "story_context" if "contextId" in data else data.get("kind")
    counts["wrongView"] = int(actual_kind != case["expectedKind"])
    sources = _source_ids(data)
    allowed, forbidden = set(case["allowedSourceIds"]), set(case["forbiddenSourceIds"])
    if allowed & forbidden:
        raise ValueError("annotation source sets overlap")
    counts["unlistedSources"] = len(sources - allowed)
    counts["forbiddenSources"] = len(sources & forbidden)
    groups = data.get("evidenceGroups", data.get("publicEvidenceGroups", []))
    observed_groups = {}
    for group in groups:
        if group["groupId"] in observed_groups:
            raise ValueError("duplicate evidence group in capture")
        observed_groups[group["groupId"]] = group
    required = case["requiredGroups"]
    if len({g["groupId"] for g in required}) != len(required):
        raise ValueError("duplicate required evidence group")
    counts["expectedGroups"] = len(required)
    for expected in required:
        actual = observed_groups.get(expected["groupId"])
        if actual is not None:
            if _semantic_json(actual["components"]) == _semantic_json(expected["components"]):
                counts["matchedGroups"] += 1
            else:
                counts["partialGroups"] += 1
    facts = _profile_facts(data)
    counts["observedFacts"] = len(facts)
    counts["unexpectedSubjectKinds"] = sum(f["subjectKind"] not in case["allowedFactSubjectKinds"] for f in facts)
    expected_facts = case["requiredFacts"]
    fingerprints = [(f["subjectKind"], f["facet"], _semantic_json(f["value"])) for f in expected_facts]
    if len(set(fingerprints)) != len(fingerprints):
        raise ValueError("duplicate required fact")
    observed = {(f["subjectKind"], f["facet"], _semantic_json(f["value"])) for f in facts}
    counts["expectedFacts"] = len(fingerprints)
    counts["matchedFacts"] = sum(value in observed for value in fingerprints)
    satisfied = (counts["expectedGroups"] == counts["matchedGroups"]
                 and counts["expectedFacts"] == counts["matchedFacts"]
                 and not any(counts[n] for n in ("partialGroups", "unexpectedSubjectKinds", "unlistedSources", "forbiddenSources", "wrongView")))
    return {"caseId": case["caseId"], "status": "SATISFIED" if satisfied else "VIOLATED", "counts": counts}


def evaluate(dataset: dict, captures: dict, dataset_hash: str, capture_hash: str) -> dict:
    case_ids = [case["caseId"] for case in dataset["cases"]]
    capture_ids = [capture["caseId"] for capture in captures["captures"]]
    if len(set(case_ids)) != len(case_ids) or len(set(capture_ids)) != len(capture_ids) or set(capture_ids) - set(case_ids):
        raise ValueError("duplicate or unrelated evaluation identity")
    by_id = {capture["caseId"]: capture["data"] for capture in captures["captures"]}
    results = []
    total = Counter(dict.fromkeys(COUNT_NAMES, 0))
    for case in dataset["cases"]:
        if case["caseId"] not in by_id:
            counts = dict.fromkeys(COUNT_NAMES, 0)
            counts["expectedGroups"] = len(case["requiredGroups"])
            counts["expectedFacts"] = len(case["requiredFacts"])
            result = {"caseId": case["caseId"], "status": "CAPTURE_MISSING", "counts": counts}
        else:
            result = evaluate_case(case, by_id[case["caseId"]])
        total.update(result["counts"])
        results.append(result)
    return {"schemaVersion": "1", "policy": "dreamecho.memory_quality.structured.v1",
            "datasetId": dataset["datasetId"], "datasetFileHash": dataset_hash, "captureFileHash": capture_hash,
            "annotationStatus": dataset["annotationStatus"], "captureOrigin": "provided_artifacts_unverified",
            "productAcceptance": "NOT_EVALUATED", "semanticUnderstanding": "NOT_MEASURED",
            "cases": results, "counts": dict(total)}


def main(argv=None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--dataset", type=Path, required=True)
    parser.add_argument("--captures", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args(argv)
    try:
        definitions = read_json(ROOT / "contracts/json-schema/dreamecho.schema.json")["$defs"]
        dataset, dataset_hash = bounded_document(args.dataset, 8 * 1024 * 1024)
        captures, capture_hash = bounded_document(args.captures, 32 * 1024 * 1024)
        validate(definitions, "MemoryQualityDatasetV1", dataset)
        validate(definitions, "MemoryQualityCapturesV1", captures)
        report = evaluate(dataset, captures, dataset_hash, capture_hash)
        validate(definitions, "MemoryQualityReportV1", report)
        resolved = args.output.resolve()
        if resolved in (args.dataset.resolve(), args.captures.resolve()):
            raise ValueError("output must not replace an input")
        with resolved.open("x", encoding="utf-8") as output:
            output.write(json.dumps(report, ensure_ascii=False, indent=2) + "\n")
        print(json.dumps({"artifact": str(resolved), "cases": len(report["cases"]),
                          "satisfied": sum(r["status"] == "SATISFIED" for r in report["cases"]),
                          "productAcceptance": "NOT_EVALUATED", "semanticUnderstanding": "NOT_MEASURED"}))
        return 0 if all(r["status"] == "SATISFIED" for r in report["cases"]) else 1
    except (ValueError, OSError, RecursionError):
        print(json.dumps({"status": "INVALID_INPUT", "detail": "Structured evaluation input or output is unavailable."}))
        return 2


if __name__ == "__main__":
    raise SystemExit(main())
