"""Exact R30 addition/inverse and real wire validation; no PG/body authority claim."""
from tests.contracts.historical_stages import stage_document
from tests.contracts.player_performance_turn_inventory import restore_pre_player_turn_definitions
from tests.contracts.logical_character_erasure_inventory import restore_pre_logical_character_erasure_definitions
import copy
import hashlib
import json
from pathlib import Path
import unittest

import rfc8785
from jsonschema import Draft202012Validator
from tests.contracts.generation_adoption_inventory import (
    GENERATION_ADOPTION_DEFS, GENERATION_ADOPTION_PATHS,
    without_generation_adoption_definitions, without_generation_adoption_public_operations,
)
from tests.contracts.private_scene_transition_inventory import restore_pre_scene_transition_definitions
from tests.contracts.private_public_consequence_inventory import restore_pre_consequence_definitions
from tests.contracts.author_runtime_inventory import AUTHOR_RUNTIME_DEFS
from tests.contracts.runtime_text_inventory import RUNTIME_TEXT_DEFS
import tests.contracts.test_private_authored_choice as choice_contracts
import tests.contracts.test_private_public_consequence as consequence_contracts

ROOT = Path(__file__).resolve().parents[2]
PRE_R30_832_JCS = '10ee306a1a8f673c47d054e320d488e232f176c8aa59d28416029e85d4d84959'


class GenerationAdoptionInventoryContracts(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.defs = json.loads((ROOT / 'contracts/json-schema/dreamecho.schema.json').read_bytes())['$defs']
        cls.api = json.loads((ROOT / 'contracts/openapi/public.openapi.json').read_bytes())
        cls.corpus = json.loads((ROOT / 'contracts/examples/policies/GenerationAdoptionGoldenCorpus.json').read_bytes())

    def assert_pre_r30(self, definitions):
        before = without_generation_adoption_definitions(restore_pre_logical_character_erasure_definitions(definitions))
        self.assertEqual(len(before), 832)
        self.assertEqual(hashlib.sha256(rfc8785.dumps(before)).hexdigest(), PRE_R30_832_JCS)

    def valid(self, name, value):
        return Draft202012Validator({'$defs': self.defs, '$ref': '#/$defs/' + name}).is_valid(value)

    def test_exact_nine_additions_restore_all832_definitions_without_mutation(self):
        historical_defs = restore_pre_player_turn_definitions(stage_document('856', 'schema')['$defs'])
        original = copy.deepcopy(historical_defs)
        self.assertEqual(len(GENERATION_ADOPTION_DEFS), 9)
        self.assertEqual(set(self.corpus['newDefinitions']), GENERATION_ADOPTION_DEFS)
        before = without_generation_adoption_definitions(historical_defs)
        self.assertEqual(set(historical_defs) - set(before), GENERATION_ADOPTION_DEFS)
        self.assert_pre_r30(historical_defs)
        self.assertEqual(historical_defs, original)
        for name in before:
            self.assertEqual(before[name], historical_defs[name])
        missing = copy.deepcopy(historical_defs)
        del missing['GenerationAdoptionReceiptV1']
        with self.assertRaises(AssertionError):
            without_generation_adoption_definitions(missing)

    def test_v4_and_r05_inverses_do_not_implicitly_remove_adoption_or_runtime(self):
        definitions = stage_document('856', 'schema')['$defs']
        before_v4 = restore_pre_scene_transition_definitions(definitions)
        before_r05 = restore_pre_consequence_definitions(before_v4)
        for name in GENERATION_ADOPTION_DEFS | AUTHOR_RUNTIME_DEFS | RUNTIME_TEXT_DEFS:
            self.assertEqual(before_v4[name], definitions[name])
            self.assertEqual(before_r05[name], definitions[name])
        self.assertEqual(without_generation_adoption_definitions(before_v4), restore_pre_scene_transition_definitions(without_generation_adoption_definitions(definitions)))
        self.assertEqual(without_generation_adoption_definitions(before_r05), restore_pre_consequence_definitions(restore_pre_scene_transition_definitions(without_generation_adoption_definitions(definitions))))

    def test_eight_unapproved_mutants_fail832_and_original788_796_views(self):
        mutations = (
            ('counter', lambda d: d['Counter'].__setitem__('maximum', 9007199254740990)),
            ('intent', lambda d: d['PlayerIntent']['oneOf'].reverse()),
            ('scene', lambda d: d['ContentScene']['properties']['title'].__setitem__('maxLength', 257)),
            ('quote', lambda d: d['QuoteAction'].__setitem__('additionalProperties', True)),
            ('caps', lambda d: d['ClientCapabilities']['properties'].__setitem__('protocolVersion', {'type': 'integer'})),
            ('runtime', lambda d: d['RuntimeExecutionResult']['oneOf'].reverse()),
            ('unknown_prefix_sibling', lambda d: d.__setitem__('GenerationAdoptionUnapprovedExtensionV1', {'type': 'string'})),
            ('old_policy', lambda d: d['PrivatePlaytestCompilerPolicy'].__setitem__('const', 'unapproved')),
        )
        original = stage_document('856', 'schema')['$defs']
        for name, mutate in mutations:
            changed = copy.deepcopy(original)
            mutate(changed)
            with self.subTest(mutant=name, baseline=832), self.assertRaises(AssertionError):
                self.assert_pre_r30(changed)
            for cls, method in ((choice_contracts.PrivateAuthoredChoiceContracts, 'test_only_approved_old_leaf_changes_and_new_definitions'), (consequence_contracts.PrivatePublicConsequenceContracts, 'test_exact_inverse_restores_all796_definitions')):
                case = cls(method)
                with self.subTest(mutant=name, baseline=cls.__name__), self.assertRaises(AssertionError):
                    case.assert_historical_definitions(changed)

    def test_two_author_routes_have_distinct_write_and_readonly_semantics(self):
        expected = (
            (GENERATION_ADOPTION_PATHS[0], 'adoptGeneratedContent', 'GenerationAdoptionRequestV1', 1048576),
            (GENERATION_ADOPTION_PATHS[1], 'readOriginalGeneratedContentAdoption', 'GenerationAdoptionOriginalQueryV1', 4096),
        )
        for path, identity, request, raw_limit in expected:
            item = self.api['paths'][path]
            self.assertEqual(set(item), {'post'})
            op = item['post']
            self.assertEqual(op['operationId'], identity)
            self.assertEqual(op['x-dreamecho-required-role'], 'AUTHOR')
            self.assertEqual(op['requestBody']['content']['application/json']['schema'], {'$ref': '../json-schema/dreamecho.schema.json#/$defs/' + request})
            self.assertEqual(op['x-dreamecho-generation-adoption-budgets'], {'requestBodyBytes': raw_limit, 'responseBodyBytes': 16384})
            idem = [p for p in op['parameters'] if p['name'] == 'Idempotency-Key']
            if identity == 'adoptGeneratedContent':
                self.assertNotIn('x-dreamecho-read-only', op)
                self.assertEqual(len(idem), 1)
                self.assertIs(idem[0]['required'], True)
                self.assertTrue({'201', '412', '428'} <= op['responses'].keys())
            else:
                self.assertIs(op['x-dreamecho-read-only'], True)
                self.assertEqual(idem, [])
            self.assertTrue({'401', '403', '409', '410', '503'} <= op['responses'].keys())
        historical_api = stage_document('856', 'public')
        restored = without_generation_adoption_public_operations(historical_api)
        self.assertEqual(len(historical_api['paths']) - len(restored['paths']), 2)
        self.assertEqual(hashlib.sha256((json.dumps(restored, ensure_ascii=False, indent=2) + '\n').encode()).hexdigest(), '6542c516d6e1644085884a621a6cceb5bd14257782f10a0d33396f0437b41eea')

    def test_unknown_route_is_not_removed_by_the_exact_two_path_inverse(self):
        changed = copy.deepcopy(self.api)
        path = '/api/dreamecho/v1/generated-content-adoptions-unapproved'
        changed['paths'][path] = copy.deepcopy(changed['paths'][GENERATION_ADOPTION_PATHS[0]])
        self.assertIn(path, without_generation_adoption_public_operations(changed)['paths'])
        del changed['paths'][GENERATION_ADOPTION_PATHS[1]]
        with self.assertRaises(AssertionError):
            without_generation_adoption_public_operations(changed)

    def test_all_nine_types_have_indexed_actual_valid_and_closed_negative_examples(self):
        index = json.loads((ROOT / 'contracts/examples/index.json').read_bytes())
        rows = [r for r in index['cases'] if r['schema'].split('/')[-1] in GENERATION_ADOPTION_DEFS]
        self.assertEqual(len(rows), 38)
        self.assertEqual({r['schema'].split('/')[-1] for r in rows if r['valid']}, GENERATION_ADOPTION_DEFS)
        self.assertEqual(sum(not r['valid'] for r in rows), 27)
        for row in rows:
            with self.subTest(file=row['file']):
                value = json.loads((ROOT / 'contracts/examples' / row['file']).read_bytes())
                self.assertEqual(self.valid(row['schema'].split('/')[-1], value), row['valid'])

    def test_world_adoption_inline_accepts_v4_entry_and_shared_transition_without_dropping_fields(self):
        request = copy.deepcopy(self.corpus['requests']['worldSynopsis'])
        template = json.loads((ROOT / 'contracts/examples/accepted/PublicPlaytestEntrySceneV4.json').read_bytes())
        scene = dict(template, characterIds=[], decisionPoints=[])
        next_id = scene['authoredSceneTransitions'][0]['optionTargets'][0]['targetSceneId']
        request['definition']['entrySceneId'] = scene['sceneId']
        request['definition']['scenes'] = [scene, {'sceneId': next_id, 'title': 'Next public scene', 'characterIds': [], 'decisionPoints': []}]
        captured = copy.deepcopy(request)
        self.assertTrue(self.valid('GenerationAdoptionRequestV1', request))
        self.assertEqual(request, captured)
        self.assertEqual(self.defs['GenerationAdoptionRequestV1']['oneOf'][2]['properties']['definition']['properties']['entrySceneId'], {'$ref': '#/$defs/SceneId'})
        for label, mutate in (
            ('wrong_entry_type', lambda r: r['definition'].__setitem__('entrySceneId', 'de_character_' + '0' * 26)),
            ('state_authority', lambda r: r.__setitem__('worldState', {'revision': 99})),
            ('runtime_scene_authority', lambda r: r['definition']['scenes'][0].__setitem__('resolved', True)),
            ('mixed_target', lambda r: r['target'].__setitem__('characterAssetId', 'de_characterasset_' + '0' * 26)),
        ):
            changed = copy.deepcopy(request)
            mutate(changed)
            with self.subTest(label=label):
                self.assertFalse(self.valid('GenerationAdoptionRequestV1', changed))
        # Optional omission is wire-compatible, but never fingerprint-equivalent.
        stripped = copy.deepcopy(request)
        del stripped['definition']['entrySceneId']
        self.assertNotEqual(rfc8785.dumps(stripped['definition']), rfc8785.dumps(request['definition']))
