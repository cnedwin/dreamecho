"""Boundary regressions: actual canonical schemas and semantically hostile projections."""
import copy
import hashlib
import json
import unittest
from pathlib import Path

import dreamecho_agent_runtime.context as boundary

ROOT = Path(__file__).resolve().parents[3]


class CanonicalSchemaTests(unittest.TestCase):
    def test_business_fingerprint_uses_rfc8785_numbers_and_utf16_key_order(self):
        # JCS normalizes integral floats and sorts keys by UTF-16 code units.
        expected = '{"\U0001f600":1,"\ufffd":2}'
        self.assertEqual(boundary.canonical_hash({"\ufffd": 2.0, "\U0001f600": 1.0}),
                         "sha256:" + hashlib.sha256(expected.encode()).hexdigest())

    def test_runtime_exposes_strict_canonical_validator(self):
        self.assertTrue(callable(getattr(boundary, "CanonicalValidator", None)),
                        "Runtime needs an actual canonical JSON Schema boundary validator")

    def test_actual_contract_examples_are_validated_without_schema_subset(self):
        validator = boundary.CanonicalValidator(ROOT / "contracts/json-schema/dreamecho.schema.json")
        index = json.loads((ROOT / "contracts/examples/index.json").read_text())
        relevant = {"ContextPack", "ActorContextPack", "DirectorContextPack", "PrivateActorContextPack",
                    "PublicActorContextPack", "AgentProposal", "RunProposal", "RuntimeCapabilityGrant",
                    "DispatchAuthorization", "SentDispatchAuthorization", "EvidenceGroup", "ProposalItem"}
        count = 0
        for case in index["cases"]:
            name = case["schema"].split("/")[-1]
            if name not in relevant:
                continue
            with self.subTest(case=case["name"]):
                value = json.loads((ROOT / "contracts/examples" / case["file"]).read_text())
                if case["valid"]:
                    validator.validate(name, value)
                else:
                    with self.assertRaises(boundary.BoundaryViolation):
                        validator.validate(name, value)
            count += 1
        self.assertGreater(count, 20)

    def test_schema_rejects_invalid_calendar_timestamp_not_only_regex(self):
        validator = boundary.CanonicalValidator(ROOT / "contracts/json-schema/dreamecho.schema.json")
        value = json.loads((ROOT / "contracts/examples/accepted/SentDispatchAuthorization.json").read_text())
        value["expiresAt"] = "2026-02-31T00:00:00Z"
        with self.assertRaises(boundary.BoundaryViolation):
            validator.validate("DispatchAuthorization", value)

    def test_remote_schema_reference_is_rejected_without_network(self):
        schema = {"$schema": "https://json-schema.org/draft/2020-12/schema", "$defs": {
            "Payload": {"$ref": "https://example.invalid/untrusted-schema.json"}}}
        with self.assertRaises(boundary.BoundaryViolation):
            boundary.CanonicalValidator.from_document(schema).validate("Payload", {})


if __name__ == "__main__":
    unittest.main()
