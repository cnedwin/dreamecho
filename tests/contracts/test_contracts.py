"""Executable positive and hostile wire-contract cases; no product runtime claims."""
import json
from pathlib import Path
import unittest

from jsonschema import Draft202012Validator, FormatChecker
from referencing import Registry, Resource
from tests.contracts.historical_stages import stage_document
from tests.contracts.author_runtime_inventory import (
    AUTHOR_RUNTIME_PATH, AUTHOR_RUNTIME_OPERATION_ID, assert_author_runtime_operation,
)

ROOT = Path(__file__).resolve().parents[2]
SCHEMA_PATH = ROOT / "contracts/json-schema/dreamecho.schema.json"


class ContractTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.schema = json.loads(SCHEMA_PATH.read_text(encoding="utf-8"))
        cls.registry = Registry().with_resource(cls.schema["$id"], Resource.from_contents(cls.schema))

    def validator(self, name):
        return Draft202012Validator({"$ref": self.schema["$id"] + "#/$defs/" + name}, registry=self.registry, format_checker=FormatChecker())

    def test_schema_is_valid(self):
        Draft202012Validator.check_schema(self.schema)

    def test_every_object_is_closed_and_every_ref_resolves(self):
        def visit(node):
            if isinstance(node, dict):
                if node.get("type") == "object":
                    self.assertIs(node.get("additionalProperties"), False)
                if "$ref" in node:
                    self.assertTrue(node["$ref"].startswith("#/$defs/"))
                    self.assertIn(node["$ref"].split("/")[-1], self.schema["$defs"])
                for value in node.values():
                    visit(value)
            elif isinstance(node, list):
                for item in node:
                    visit(item)
        visit(self.schema)

    def test_examples(self):
        index = json.loads((ROOT / "contracts/examples/index.json").read_text(encoding="utf-8"))
        for case in index["cases"]:
            with self.subTest(case=case["file"]):
                value = json.loads((ROOT / "contracts/examples" / case["file"]).read_text(encoding="utf-8"))
                errors = list(self.validator(case["schema"].split("/")[-1]).iter_errors(value))
                self.assertEqual(not errors, case["valid"], "\n".join(e.message for e in errors))

    def test_wire_primitives(self):
        for name, valid, invalid in [
            ("TurnId", "de_turn_" + "0" * 26, "de_run_" + "0" * 26),
            ("Hash", "sha256:" + "a" * 64, "a" * 64),
            ("UtcTimestamp", "2026-10-31T00:00:00Z", "2026-10-31T00:00:00+00:00"),
            ("CreditUnits", "9007199254740992", 2),
            ("Counter", 9007199254740991, 9007199254740992),
        ]:
            with self.subTest(name=name):
                self.assertTrue(self.validator(name).is_valid(valid))
                self.assertFalse(self.validator(name).is_valid(invalid))

    def test_no_undeclared_fields_in_examples(self):
        index = json.loads((ROOT / "contracts/examples/index.json").read_text(encoding="utf-8"))
        for case in index["cases"]:
            if not case["valid"]:
                continue
            value = json.loads((ROOT / "contracts/examples" / case["file"]).read_text(encoding="utf-8"))
            if not isinstance(value, dict):
                continue
            value["arbitraryStatePatch"] = {"wallet": 999}
            self.assertFalse(self.validator(case["schema"].split("/")[-1]).is_valid(value), case["file"])

    def test_openapi_inventory_and_canonical_components(self):
        expected_counts = {"public": 77, "internal": 9, "runtime": 2}
        historical_schema = stage_document("856", "schema")
        identities = set()
        for name, expected_count in expected_counts.items():
            doc = (stage_document("856", name) if name in ("public", "runtime") else
                   json.loads((ROOT / f"contracts/openapi/{name}.openapi.json").read_text(encoding="utf-8")))
            self.assertEqual(doc["openapi"], "3.1.1")
            self.assertTrue(doc["security"])
            for definition, reference in doc["components"]["schemas"].items():
                self.assertEqual(reference, {"$ref": "../json-schema/dreamecho.schema.json#/$defs/" + definition})
                self.assertIn(definition, historical_schema["$defs"])
            count = 0
            for path, item in doc["paths"].items():
                self.assertTrue(path.startswith("/api/dreamecho/v1/" if name == "public" else "/internal/dreamecho/v1/"))
                for method, operation in item.items():
                    count += 1
                    self.assertNotIn(operation["operationId"], identities)
                    identities.add(operation["operationId"])
                    is_author_runtime = (name, path, method, operation["operationId"]) == (
                        "runtime", AUTHOR_RUNTIME_PATH, "post", AUTHOR_RUNTIME_OPERATION_ID,
                    )
                    if is_author_runtime:
                        assert_author_runtime_operation(self, name, path, method, operation, historical_schema["$defs"])
                    if method == "post" and not operation.get("x-dreamecho-read-only") and not operation.get("x-dreamecho-non-replayable") and not is_author_runtime:
                        idem = [p for p in operation["parameters"] if p["name"] == "Idempotency-Key"]
                        self.assertEqual(len(idem), 1)
                        self.assertTrue(idem[0]["required"])
                    if operation.get("x-dreamecho-non-replayable"):
                        self.assertEqual(name, "runtime")
                        self.assertFalse(any(p["name"] == "Idempotency-Key" for p in operation["parameters"]))
                    self.assertIn("401", operation["responses"])
                    self.assertIn("409", operation["responses"])
                    self.assertIn("X-DreamEcho-Request-Id", next(iter(operation["responses"].values()))["headers"])
            self.assertEqual(count, expected_count)

    def test_event_wrappers_use_registered_canonical_identity(self):
        for name, definition in [("stream", "StreamEvent"), ("domain", "DomainEvent")]:
            wrapper = json.loads((ROOT / f"contracts/events/{name}.schema.json").read_text(encoding="utf-8"))
            self.assertEqual(wrapper["$ref"], self.schema["$id"] + "#/$defs/" + definition)
            Draft202012Validator.check_schema(wrapper)

    def test_public_profile_control_target_cannot_supply_authority(self):
        request = json.loads((ROOT / "contracts/examples/accepted/ProfileControlRequest.json").read_text(encoding="utf-8"))
        for selector in [
            {"kind": "current_principal"},
            {"kind": "story", "instanceId": "de_instance_" + "0" * 26, "branchId": "de_branch_" + "0" * 26},
            {"kind": "character", "instanceId": "de_instance_" + "0" * 26, "branchId": "de_branch_" + "0" * 26, "observerCharacterId": "de_character_" + "0" * 26},
        ]:
            request["scope"] = selector.copy()
            self.assertTrue(self.validator("ProfileControlRequest").is_valid(request))
            for field, value in [("tenantId", "de_tenant_" + "0" * 26), ("principalId", "de_principal_" + "0" * 26), ("permissions", ["profile.personalize"])]:
                request["scope"] = {**selector, field: value}
                self.assertFalse(self.validator("ProfileControlRequest").is_valid(request))

    def test_build_manifest_requires_compatibility_metadata(self):
        manifest = json.loads((ROOT / "contracts/examples/accepted/ContractBuildManifest.json").read_text(encoding="utf-8"))
        manifest.pop("compatibility", None)
        self.assertFalse(self.validator("ContractBuildManifest").is_valid(manifest))

    def test_public_request_graph_cannot_accept_internal_read_scope(self):
        public = json.loads((ROOT / "contracts/openapi/public.openapi.json").read_text(encoding="utf-8"))
        def reachable(name, seen):
            if name in seen:
                return
            seen.add(name)
            def walk(node):
                if isinstance(node, dict):
                    if "$ref" in node:
                        reachable(node["$ref"].split("/")[-1], seen)
                    for value in node.values():
                        walk(value)
                elif isinstance(node, list):
                    for value in node:
                        walk(value)
            walk(self.schema["$defs"][name])
        multipart = {
            "/api/dreamecho/v1/media/imports": {
                "metadata": "MediaImportMetadataV1", "media": "MediaBinaryV1",
            },
            "/api/dreamecho/v1/authoring-assets/v2/uploads": {
                "metadata": "AuthoringAssetUploadRequestV2", "media": None,
            },
        }
        for path, item in public["paths"].items():
            for operation in item.values():
                if "requestBody" not in operation:
                    continue
                content = operation["requestBody"]["content"]
                self.assertEqual(set(content), {"multipart/form-data"} if path in multipart else {"application/json"}, path)
                schema = next(iter(content.values()))["schema"]
                if path in multipart:
                    self.assertEqual(schema.get("type"), "object", path)
                    self.assertIs(schema.get("additionalProperties"), False, path)
                    self.assertEqual(set(schema.get("required", [])), {"metadata", "media"}, path)
                    self.assertEqual(set(schema.get("properties", {})), {"metadata", "media"}, path)
                    for field, expected in multipart[path].items():
                        value = schema["properties"][field]
                        if expected is None:
                            self.assertEqual(value, {"type": "string", "format": "binary"}, path)
                        else:
                            self.assertEqual(value, {"$ref": "../json-schema/dreamecho.schema.json#/$defs/" + expected}, path)
                names = set()
                def walk_request(node):
                    if isinstance(node, dict):
                        if "$ref" in node:
                            ref = node["$ref"]
                            if ref.startswith("#/components/schemas/"):
                                component = ref.split("/")[-1]
                                ref = public["components"]["schemas"][component]["$ref"]
                            self.assertTrue(ref.startswith("../json-schema/dreamecho.schema.json#/$defs/"), ref)
                            reachable(ref.split("/")[-1], names)
                        for value in node.values():
                            walk_request(value)
                    elif isinstance(node, list):
                        for value in node:
                            walk_request(value)
                walk_request(schema)
                self.assertTrue(names.isdisjoint({"ReadScope", "PrincipalReadScope", "PublicSceneReadScope", "CharacterReadScope", "SourceGrant", "CapabilityGrant"}), path)


if __name__ == "__main__":
    unittest.main()
