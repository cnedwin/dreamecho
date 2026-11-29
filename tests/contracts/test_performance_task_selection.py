"""Request selection and persisted preference slots have different semantics."""
import json
import unittest
from copy import deepcopy
from pathlib import Path

from jsonschema import Draft202012Validator

ROOT = Path(__file__).resolve().parents[2]
DEFINITIONS = json.loads((ROOT / "contracts/json-schema/dreamecho.schema.json").read_text(encoding="utf-8"))["$defs"]


def errors(name, value):
    return list(Draft202012Validator({"$defs": DEFINITIONS, "$ref": f"#/$defs/{name}"}).iter_errors(value))


def player_quote_request():
    quote = json.loads((ROOT / "contracts/examples/accepted/CreatePerformanceRetailQuoteRequest.json").read_text(encoding="utf-8"))
    selector = json.loads((ROOT / "contracts/examples/accepted/PlayerMediaSourceSelectorV1.json").read_text(encoding="utf-8"))
    return {"schemaVersion": "2", "modeKey": "quick_chat", "offerKey": "story_image_standard_offer", "catalogTag": quote["catalogTag"], "preferenceTag": quote["preferenceTag"], "entitlementRevision": quote["entitlementRevision"], "source": {"kind": "world_committed", "world": selector}, "capability": "story_image", "parameters": {"kind": "image", "width": 512, "height": 512}, "procurement": {"allowBackup": False, "allowUncertainPrimaryBackup": False, "maxGenerationCalls": 1, "maxReadOnlyPollCalls": 0}}


class PerformanceTaskSelectionTests(unittest.TestCase):
    def test_live_player_quote_requires_exact_mode_while_stored_legacy_remains_readable(self):
        api = json.loads((ROOT / "contracts/openapi/public.openapi.json").read_text(encoding="utf-8"))
        request_schema = api["paths"]["/api/dreamecho/v2/image-video/player/quotes"]["post"]["requestBody"]["content"]["application/json"]["schema"]["$ref"].split("/")[-1]
        value = player_quote_request()
        self.assertEqual(errors(request_schema, value), [])
        for mode in (None, "unknown_mode", ""):
            with self.subTest(mode=mode):
                self.assertTrue(errors(request_schema, value | {"modeKey": mode}))
        self.assertEqual(errors("ImageVideoPlayerQuoteRequestV2", value | {"modeKey": None}), [])

    def test_actual_retail_request_accepts_each_mode_for_player_visual_task(self):
        request = json.loads((ROOT / "contracts/examples/accepted/CreatePerformanceRetailQuoteRequest.json").read_text(encoding="utf-8"))
        purpose = json.loads((ROOT / "contracts/examples/accepted/PlayerMediaDerivativePurposeV1.json").read_text(encoding="utf-8"))
        for capability in ("story_image", "story_video"):
            for mode in ("quick_chat", "deep_story", "soul_mate"):
                with self.subTest(capability=capability, mode=mode):
                    candidate = deepcopy(request)
                    candidate["task"]["purpose"] = purpose
                    candidate["task"]["selection"] = {"capability": capability, "modeKey": mode, "offerKey": capability + "_standard_offer"}
                    candidate["task"]["parameters"] = {"kind": "image", "width": 512, "height": 512} if capability == "story_image" else {"kind": "video", "width": 512, "height": 512, "durationMs": 1000, "framesPerSecond": 24, "mimeType": "video/mp4"}
                    self.assertEqual(errors("CreatePerformanceRetailQuoteRequest", candidate), [])

    def test_persisted_preference_slots_stay_mode_independent_for_visuals(self):
        for capability in ("story_image", "story_video"):
            value = {"capability": capability, "modeKey": None, "offerKey": capability + "_standard_offer"}
            self.assertEqual(errors("PerformancePreferredOfferV1", value), [])
            value["modeKey"] = "quick_chat"
            self.assertTrue(errors("PerformancePreferredOfferV1", value))

    def test_task_selection_rejects_invalid_modes_and_unknown_fields(self):
        value = {"capability": "story_image", "modeKey": "quick_chat", "offerKey": "story_image_standard_offer"}
        for patch in ({"modeKey": "unknown_mode"}, {"modeKey": ""}, {"modeKey": 1}, {"unknown": True}, {"capability": "director_text"}):
            with self.subTest(patch=patch):
                self.assertTrue(errors("PerformanceTaskOfferSelectionV1", value | patch))


if __name__ == "__main__":
    unittest.main()
