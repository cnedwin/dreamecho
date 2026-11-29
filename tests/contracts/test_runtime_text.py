from tests.contracts.historical_stages import stage_document
"""Actual wire validation and exact cross-line historical compatibility checks.

These cases do not authorize dispatch, establish supplier finality, or turn
absent Runtime usage into zero. Core owns arithmetic and receipt bindings.
"""
from tests.contracts.player_performance_turn_inventory import restore_pre_player_turn_definitions
from tests.contracts.logical_character_erasure_inventory import restore_pre_logical_character_erasure_definitions
from tests.contracts.generation_adoption_inventory import GENERATION_ADOPTION_DEFS, without_generation_adoption_definitions, without_generation_adoption_public_operations
import copy
import hashlib
import json
from pathlib import Path
import unittest

import rfc8785
from jsonschema import Draft202012Validator

from tests.contracts.runtime_text_inventory import RUNTIME_TEXT_DEFS, without_runtime_text_definitions
from tests.contracts.author_runtime_inventory import without_author_runtime_definitions
from tests.contracts.private_scene_transition_inventory import restore_pre_scene_transition_definitions
from tests.contracts.private_public_consequence_inventory import restore_pre_consequence_definitions
import tests.contracts.test_private_authored_choice as choice_contracts
import tests.contracts.test_private_public_consequence as consequence_contracts


ROOT = Path(__file__).resolve().parents[2]
EXAMPLES = ROOT / 'contracts/examples'


class RuntimeTextContracts(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.schema = json.loads((ROOT / 'contracts/json-schema/dreamecho.schema.json').read_bytes())
        cls.defs = cls.schema['$defs']
        cls.index = json.loads((EXAMPLES / 'index.json').read_bytes())

    def validator(self, name):
        return Draft202012Validator({'$ref': '#/$defs/' + name, '$defs': self.defs})

    def fixture(self, name):
        return json.loads((EXAMPLES / 'accepted' / (name + '.json')).read_bytes())

    def test_all_nine_types_have_actual_positive_and_hostile_indexed_examples(self):
        self.assertEqual(len(RUNTIME_TEXT_DEFS), 9)
        self.assertTrue(RUNTIME_TEXT_DEFS <= self.defs.keys())
        rows = [row for row in self.index['cases'] if row['schema'].split('/')[-1] in RUNTIME_TEXT_DEFS]
        self.assertEqual({row['schema'].split('/')[-1] for row in rows if row['valid']}, RUNTIME_TEXT_DEFS)
        self.assertEqual({row['schema'].split('/')[-1] for row in rows if not row['valid']}, RUNTIME_TEXT_DEFS)
        for row in rows:
            with self.subTest(file=row['file']):
                actual = self.validator(row['schema'].split('/')[-1]).is_valid(json.loads((EXAMPLES / row['file']).read_bytes()))
                self.assertEqual(actual, row['valid'])

    def test_each_transport_variant_is_disjoint_closed_and_required(self):
        names = ('RuntimeTextTransportNotSentV1', 'RuntimeTextTransportResponseV1', 'RuntimeTextTransportUnknownV1')
        union = self.validator('RuntimeTextTransportObservationV1')
        for name in names:
            value = self.fixture(name)
            self.assertTrue(union.is_valid(value))
            self.assertEqual(sum(self.validator(n).is_valid(value) for n in names), 1)
            for field in value:
                missing = copy.deepcopy(value)
                del missing[field]
                self.assertFalse(union.is_valid(missing), (name, field))
            for extra in ('cost', 'costUnits', 'providerCost', 'executionKnowledge'):
                self.assertFalse(union.is_valid({**value, extra: '0'}), (name, extra))
            self.assertFalse(union.is_valid({**value, 'state': None}))
            self.assertFalse(union.is_valid({**value, 'state': 1}))

    def test_absent_usage_is_distinct_from_explicit_reported_zero_and_null_cache(self):
        union = self.validator('RuntimeTextUsageObservationV1')
        absent = {'kind': 'absent'}
        zero = {'kind': 'reported', 'inputTokens': 0, 'outputTokens': 0, 'totalTokens': 0, 'cachedInputTokens': None}
        self.assertTrue(union.is_valid(absent))
        self.assertTrue(union.is_valid(zero))
        self.assertNotEqual(rfc8785.dumps(absent), rfc8785.dumps(zero))
        self.assertFalse(union.is_valid({**absent, 'inputTokens': 0, 'outputTokens': 0, 'totalTokens': 0}))
        self.assertFalse(union.is_valid({key: value for key, value in zero.items() if key != 'cachedInputTokens'}))
        for field in ('inputTokens', 'outputTokens', 'totalTokens'):
            for value in (-1, True, '0', None, 9007199254740992):
                self.assertFalse(union.is_valid({**zero, field: value}), (field, value))
        # JSON Schema cannot compare token fields; actual Core semantic tests
        # own addition, cache <= input, and durable provider-call binding.
        self.assertTrue(union.is_valid({**zero, 'totalTokens': 1}))

    def test_execution_envelope_requires_typed_identity_and_has_no_cost_authority(self):
        observation = self.fixture('RuntimeTextExecutionObservationV1')
        validator = self.validator('RuntimeTextExecutionObservationV1')
        for field in observation:
            missing = copy.deepcopy(observation)
            del missing[field]
            self.assertFalse(validator.is_valid(missing), field)
        for field, value in [('schemaVersion', 1), ('providerCallId', 'de_writer_' + '0' * 26), ('dispatchAuthorizationId', 'de_operation_' + '0' * 26), ('runtimeRequestHash', '0' * 64), ('executionFence', True), ('authorityGeneration', -1)]:
            self.assertFalse(validator.is_valid({**observation, field: value}), field)
        for field in ('cost', 'currency', 'price', 'finality', 'retryAuthorized'):
            self.assertFalse(validator.is_valid({**observation, field: 'untrusted'}), field)
        result = self.fixture('RuntimeTextExecutionResultV1')
        result_validator = self.validator('RuntimeTextExecutionResultV1')
        self.assertTrue(result_validator.is_valid(result))
        self.assertFalse(result_validator.is_valid({**result, 'observations': [observation] * 5}))
        self.assertFalse(result_validator.is_valid({**result, 'schemaVersion': 1}))

    def test_r05_only_inverse_retains_all_runtime_types_for_the805_baseline(self):
        historical_defs = restore_pre_player_turn_definitions(stage_document('856', 'schema')['$defs'])
        original = copy.deepcopy(historical_defs)
        pre_r05 = restore_pre_consequence_definitions(without_author_runtime_definitions(restore_pre_scene_transition_definitions(without_generation_adoption_definitions(restore_pre_logical_character_erasure_definitions(historical_defs)))))
        self.assertEqual(len(pre_r05), 805)
        for name in RUNTIME_TEXT_DEFS:
            self.assertEqual(pre_r05[name], historical_defs[name])
        older = without_runtime_text_definitions(pre_r05)
        self.assertEqual(len(older), 796)
        self.assertEqual(hashlib.sha256(rfc8785.dumps(older)).hexdigest(), consequence_contracts.BASE_DEFS_HASH)
        self.assertEqual(historical_defs, original)
        for name in older:
            self.assertEqual(older[name], pre_r05[name])
        missing = copy.deepcopy(historical_defs)
        del missing['RuntimeTextUsageAbsentV1']
        with self.assertRaises(AssertionError):
            without_runtime_text_definitions(missing)

    def test_eight_unauthorized_mutants_cannot_hide_behind_either_historical_inverse(self):
        def field(name, value):
            return lambda defs: defs['Counter'].__setitem__(name, value)
        mutations = (
            ('counter_bound', field('maximum', 9007199254740990)),
            ('player_intent_order', lambda d: d['PlayerIntent']['oneOf'].reverse()),
            ('scene_title_bound', lambda d: d['ContentScene']['properties']['title'].__setitem__('maxLength', 257)),
            ('quote_open_object', lambda d: d['QuoteAction'].__setitem__('additionalProperties', True)),
            ('caps_protocol', lambda d: d['ClientCapabilities']['properties'].__setitem__('protocolVersion', {'type': 'integer'})),
            ('legacy_runtime_union', lambda d: d['RuntimeExecutionResult']['oneOf'].reverse()),
            ('unlisted_prefix_type', lambda d: d.__setitem__('RuntimeTextUnapprovedSiblingV1', {'type': 'string'})),
            ('old_policy_literal', lambda d: d['PrivatePlaytestCompilerPolicy'].__setitem__('const', 'unapproved')),
        )
        self.assertEqual(len(mutations), 8)
        for label, mutate in mutations:
            for case_type, method in (
                (choice_contracts.PrivateAuthoredChoiceContracts, 'test_only_approved_old_leaf_changes_and_new_definitions'),
                (consequence_contracts.PrivatePublicConsequenceContracts, 'test_exact_inverse_restores_all796_definitions'),
            ):
                with self.subTest(mutant=label, historical=case_type.__name__):
                    original = stage_document('856', 'schema')['$defs']
                    changed = copy.deepcopy(original)
                    mutate(changed)
                    self.assertNotEqual(changed, original)
                    case = case_type(method)
                    with self.assertRaises(AssertionError):
                        case.assert_historical_definitions(changed)
