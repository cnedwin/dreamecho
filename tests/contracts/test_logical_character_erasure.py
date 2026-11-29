"""Actual schema validation and exact L11 inverse; not body-read permission."""
from tests.contracts.historical_stages import stage_document
from tests.contracts.player_performance_turn_inventory import restore_pre_player_turn_definitions
from tests.contracts.template_director_inventory import restore_pre_template_director_definitions
from tests.contracts.later_playtest_projection_inventory import restore_pre_world_editor_v5_definitions
import copy
import hashlib
import json
from pathlib import Path
import unittest

import rfc8785
from jsonschema import Draft202012Validator
from tests.contracts.logical_character_erasure_inventory import (
    EXACT_LOGICAL_ERASURE_OBJECTS, restore_pre_logical_character_erasure_definitions,
)
from tests.contracts.generation_adoption_inventory import (
    GENERATION_ADOPTION_DEFS, without_generation_adoption_definitions,
)
from tests.contracts.private_scene_transition_inventory import restore_pre_scene_transition_definitions

ROOT = Path(__file__).resolve().parents[2]
PRE832 = '10ee306a1a8f673c47d054e320d488e232f176c8aa59d28416029e85d4d84959'


class LogicalCharacterErasureContracts(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.defs = json.loads((ROOT / 'contracts/json-schema/dreamecho.schema.json').read_bytes())['$defs']
        cls.legacy = json.loads((ROOT / 'contracts/examples/accepted/CharacterAssetErased.json').read_bytes())

    def valid(self, value):
        return Draft202012Validator({'$defs': self.defs, '$ref': '#/$defs/CharacterAssetErased'}).is_valid(value)

    def test_legacy_exact_three_keys_remain_valid_without_default_scope(self):
        self.assertEqual(set(self.legacy), {'availability', 'metadata', 'erasedAt'})
        original = rfc8785.dumps(self.legacy)
        self.assertTrue(self.valid(self.legacy))
        self.assertEqual(rfc8785.dumps(self.legacy), original)
        self.assertNotIn('erasureScope', self.legacy)
        body = self.defs['CharacterAssetErased']
        self.assertEqual(body['required'], ['availability', 'metadata', 'erasedAt'])
        self.assertEqual(body['properties']['erasureScope'], {'$ref': '#/$defs/ContentErasureScope'})
        self.assertNotIn('default', body['properties']['erasureScope'])

    def test_explicit_scope_is_closed_typed_and_cannot_supply_body_authority(self):
        for scope in ['logical_revision', 'owner_body_hash']:
            with self.subTest(scope=scope):
                self.assertTrue(self.valid({**self.legacy, 'erasureScope': scope}))
        for scope in [None, True, 1, [], {}, '', 'logical', 'future_scope']:
            with self.subTest(scope=scope):
                self.assertFalse(self.valid({**self.legacy, 'erasureScope': scope}))
        for key in self.legacy:
            value = {**self.legacy, 'erasureScope': 'logical_revision'}
            del value[key]
            self.assertFalse(self.valid(value))
        for key in ['definition', 'body', 'sourceBody', 'governanceProof', 'permission']:
            self.assertFalse(self.valid({**self.legacy, 'erasureScope': 'logical_revision', key: {}}))
        invalid = copy.deepcopy(self.legacy)
        invalid['metadata']['characterAssetId'] = 'de_character_' + '0' * 26
        self.assertFalse(self.valid(invalid))

    def test_exact_two_object_inverse_restores_all832_original_definitions(self):
        historical_defs = restore_pre_player_turn_definitions(stage_document('856', 'schema')['$defs'])
        original = copy.deepcopy(historical_defs)
        restored = restore_pre_logical_character_erasure_definitions(historical_defs)
        self.assertEqual(len(restored), 841)
        changed = {name for name in restored if restored[name] != historical_defs[name]}
        self.assertEqual(changed, {'CharacterAssetErased', 'CharacterAssetSnapshot'})
        for name, expected in EXACT_LOGICAL_ERASURE_OBJECTS['before'].items():
            self.assertEqual(restored[name], expected)
        old = without_generation_adoption_definitions(restored)
        self.assertEqual(len(old), 832)
        self.assertEqual(hashlib.sha256(rfc8785.dumps(old)).hexdigest(), PRE832)
        self.assertEqual(historical_defs, original)

    def test_adoption_and_v4_inverses_do_not_hide_the_erasure_marker(self):
        removed_adoption = without_generation_adoption_definitions(self.defs)
        # Later exact layers must be reversed before the frozen V4 slot check.
        # Their helpers reject changed/partial inventories and retain unknowns.
        pre_v5 = restore_pre_world_editor_v5_definitions(
            restore_pre_template_director_definitions(self.defs))
        removed_v4 = restore_pre_scene_transition_definitions(pre_v5)
        for name in EXACT_LOGICAL_ERASURE_OBJECTS['after']:
            self.assertEqual(removed_adoption[name], self.defs[name])
            self.assertEqual(removed_v4[name], self.defs[name])
        restored = restore_pre_logical_character_erasure_definitions(self.defs)
        for name in GENERATION_ADOPTION_DEFS:
            self.assertEqual(restored[name], self.defs[name])
        self.assertEqual(
            without_generation_adoption_definitions(restored),
            restore_pre_logical_character_erasure_definitions(removed_adoption),
        )

    def test_strict_inverse_refuses_unapproved_old_shape_union_or_policy_mutants(self):
        mutations = (
            ('required', lambda d: d['CharacterAssetErased']['required'].append('erasureScope')),
            ('legacy_const', lambda d: d['CharacterAssetErased']['properties']['availability'].__setitem__('const', 'available')),
            ('scope_ref', lambda d: d['CharacterAssetErased']['properties'].__setitem__('erasureScope', {'type': 'string'})),
            ('runtime_union', lambda d: d['CharacterAssetSnapshot']['oneOf'].reverse()),
            ('old_policy', lambda d: d['CharacterAssetSnapshot']['x-dreamecho-erasure-policy'].__setitem__('archive', 'unapproved')),
            ('unknown_field', lambda d: d['CharacterAssetErased']['properties'].__setitem__('body', {'type': 'string'})),
        )
        for label, mutate in mutations:
            changed = copy.deepcopy(self.defs)
            mutate(changed)
            with self.subTest(label=label), self.assertRaises(AssertionError):
                restore_pre_logical_character_erasure_definitions(changed)
        changed = copy.deepcopy(self.defs)
        changed['CharacterAssetErasedUnapprovedSibling'] = {'type': 'string'}
        restored = without_generation_adoption_definitions(restore_pre_logical_character_erasure_definitions(changed))
        self.assertIn('CharacterAssetErasedUnapprovedSibling', restored)
        self.assertNotEqual(hashlib.sha256(rfc8785.dumps(restored)).hexdigest(), PRE832)
