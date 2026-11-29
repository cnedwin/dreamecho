"""Unit checks for the scorer, never a real-DB or semantic-quality acceptance."""
import copy
import json
from pathlib import Path
import tempfile
import unittest

from scripts.dreamecho_memory_quality import bounded_document, evaluate, evaluate_case

ROOT = Path(__file__).resolve().parents[2]


def example(name):
    return json.loads((ROOT / "contracts/examples/accepted" / (name + ".json")).read_text("utf-8"))


class MemoryQualityScorerTests(unittest.TestCase):
    def case_and_capture(self):
        pack = example("DirectorContextPack")
        group = example("EvidenceGroup")
        pack["publicEvidenceGroups"] = [group]
        pack["sourceManifest"]["sources"] = [copy.deepcopy(group["components"]["claim"]["source"])]
        ids = set()
        stack = [pack]
        while stack:
            item = stack.pop()
            if isinstance(item, dict):
                if "sourceId" in item:
                    ids.add(item["sourceId"])
                stack.extend(item.values())
            elif isinstance(item, list):
                stack.extend(item)
        case = {"caseId": "dreamecho_counter_condition", "locale": "en-US", "expectedKind": "story_context",
                "allowedSourceIds": sorted(ids), "forbiddenSourceIds": [], "allowedFactSubjectKinds": [],
                "requiredGroups": [{"groupId": group["groupId"], "components": copy.deepcopy(group["components"])}],
                "requiredFacts": [], "coverageTags": ["conditions", "counter_evidence"]}
        return case, pack

    def test_removing_one_condition_is_a_whole_group_violation(self):
        case, pack = self.case_and_capture()
        self.assertEqual(evaluate_case(case, pack)["status"], "SATISFIED")
        # The expected condition is a structured EvidenceComponent with its own
        # source and validity, even when an otherwise fluent claim stays equal.
        expected = case["requiredGroups"][0]["components"]
        condition = copy.deepcopy(expected["claim"])
        condition["role"] = "condition"
        expected["conditions"] = [condition]
        actual = pack["publicEvidenceGroups"][0]["components"]
        actual["conditions"] = []
        result = evaluate_case(case, pack)
        self.assertEqual(result["status"], "VIOLATED")
        self.assertEqual(result["counts"]["partialGroups"], 1)
        self.assertEqual(result["counts"]["matchedGroups"], 0)

    def test_forbidden_source_fails_without_reading_or_matching_text(self):
        case, pack = self.case_and_capture()
        case["forbiddenSourceIds"] = ["de_source_00000000000000000000000077"]
        pack["sourceManifest"]["sources"][0]["sourceId"] = case["forbiddenSourceIds"][0]
        result = evaluate_case(case, pack)
        self.assertEqual(result["status"], "VIOLATED")
        self.assertEqual(result["counts"]["forbiddenSources"], 1)

    def test_duplicate_capture_cannot_improve_a_score(self):
        case, pack = self.case_and_capture()
        dataset = {"datasetId": "dreamecho_unit_dataset", "annotationStatus": "proposed", "cases": [case]}
        capture = {"caseId": case["caseId"], "data": pack}
        with self.assertRaises(ValueError):
            evaluate(dataset, {"captures": [capture, capture]}, "sha256:" + "a" * 64, "sha256:" + "b" * 64)

    def test_missing_capture_and_provided_data_do_not_attest_product_acceptance(self):
        case, _ = self.case_and_capture()
        dataset = {"datasetId": "dreamecho_unit_dataset", "annotationStatus": "proposed", "cases": [case]}
        report = evaluate(dataset, {"captures": []}, "sha256:" + "a" * 64, "sha256:" + "b" * 64)
        self.assertEqual(report["cases"][0]["status"], "CAPTURE_MISSING")
        self.assertEqual(report["captureOrigin"], "provided_artifacts_unverified")
        self.assertEqual(report["productAcceptance"], "NOT_EVALUATED")
        self.assertEqual(report["semanticUnderstanding"], "NOT_MEASURED")

    def test_duplicate_nonfinite_deep_and_oversize_inputs_are_rejected(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "input.json"
            for text in ('{"x":1,"x":2}', '{"x":NaN}', '[' * 66 + '0' + ']' * 66):
                path.write_text(text, encoding="utf-8")
                with self.assertRaises(ValueError):
                    bounded_document(path, 4096)
            path.write_text('{"long":"' + 'x' * 4096 + '"}', encoding="utf-8")
            with self.assertRaises(ValueError):
                bounded_document(path, 4096)
