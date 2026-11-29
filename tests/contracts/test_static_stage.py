"""Canonical static state rules; these checks do not certify device rendering."""
import copy
import hashlib
import json
import unittest
from pathlib import Path

import rfc8785
from jsonschema import Draft202012Validator, FormatChecker

ROOT = Path(__file__).resolve().parents[2]
POLICY = {
    "avatarSemantics": "static_avatar_finite_expression_v2",
    "gestureSemantics": "finite_static_caption_v1",
    "intensitySemantics": "integer_0_100_buckets_0_1_33_34_66_67_100_v1",
    "stageStateSemantics": "sticky_sequence_scene_reset_v1",
}


class StaticStageContracts(unittest.TestCase):
    def setUp(self):
        self.schema = json.loads((ROOT / "contracts/json-schema/dreamecho.schema.json").read_bytes())

    def validator(self, name):
        self.assertIn(name, self.schema["$defs"])
        return Draft202012Validator({"$defs": self.schema["$defs"], "$ref": "#/$defs/" + name}, format_checker=FormatChecker())

    def test_new_policy_is_closed_and_has_a_different_jcs_identity(self):
        old = json.loads((ROOT / "contracts/examples/accepted/Static2DSemanticsPolicy.json").read_bytes())
        new = {**old, **POLICY}
        self.assertTrue(self.validator("Static2DSemanticsPolicy").is_valid(new))
        self.assertEqual({key: old.get(key) for key in POLICY}, POLICY)
        previous = {key: value for key, value in old.items() if key not in POLICY or key == "avatarSemantics"}
        previous["avatarSemantics"] = "static_avatar_expression_fallback_v1"
        self.assertNotEqual(hashlib.sha256(rfc8785.dumps(old)).digest(), hashlib.sha256(rfc8785.dumps(previous)).digest())
        for key in POLICY:
            bad = copy.deepcopy(new); bad[key] = "invented"
            self.assertFalse(self.validator("Static2DSemanticsPolicy").is_valid(bad))

    def test_shared_corpus_is_canonical_wire_not_an_unvalidated_dsl(self):
        path = ROOT / "contracts/examples/policies/StaticStageGoldenCorpus.json"
        self.assertTrue(path.is_file(), "missing shared static golden corpus")
        corpus = json.loads(path.read_bytes())
        self.assertTrue(self.validator("StaticStageGoldenCorpus").is_valid(corpus))
        self.assertEqual(len(corpus["cases"]), 8)
        self.assertEqual(len({case["name"] for case in corpus["cases"]}), 8)
        boundaries = set()
        for case in corpus["cases"]:
            plan = case["plan"]
            self.assertTrue(self.validator("PresentationPlan").is_valid(plan), case["name"])
            self.assertEqual(json.loads(rfc8785.dumps(plan)), plan)
            for cue in plan["orderedCues"]:
                if cue["type"] in ("expression", "gesture"): boundaries.add(cue["intensity"])
            for sample in case["samples"]:
                self.assertLess(sample["throughSequence"], len(plan["orderedCues"]))
            bad = copy.deepcopy(corpus); bad["cases"][0]["plan"]["orderedCues"][0]["unexpected"] = "private"
            self.assertFalse(self.validator("StaticStageGoldenCorpus").is_valid(bad))
        self.assertTrue({0, 1, 33, 34, 66, 67, 100}.issubset(boundaries))

    def test_wire_direction_values_remain_strict(self):
        character = "de_character_" + "0" * 26
        for kind, field, choices in (("expression", "expression", ("neutral", "smile", "sad", "surprised", "concerned", "angry")), ("gesture", "gesture", ("none", "nod", "shake_head", "wave", "point"))):
            value = {"cueId": "de_cue_" + "0" * 26, "sequence": 0, "startOffsetMs": 0, "durationMs": 0, "type": kind, "characterId": character, field: choices[0], "intensity": 0}
            validator = self.validator("ExpressionCue" if kind == "expression" else "GestureCue")
            for choice in choices:
                for intensity in (0, 1, 33, 34, 66, 67, 100): self.assertTrue(validator.is_valid({**value, field: choice, "intensity": intensity}))
            for intensity in (-1, 101, 0.7, "40", True): self.assertFalse(validator.is_valid({**value, "intensity": intensity}))
            self.assertFalse(validator.is_valid({**value, field: "injected"}))

    def test_development_story_requires_directions_before_purchase(self):
        story = json.loads((ROOT / "contracts/examples/accepted/D1DevelopmentStory.json").read_bytes())
        self.assertEqual(set(story["compatibilityRequirements"]["requiredCueKinds"]), {"scene", "dialogue", "expression", "gesture"})
