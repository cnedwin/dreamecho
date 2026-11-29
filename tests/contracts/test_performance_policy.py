"""S1 policy contract declarations; no HTTP, dispatch, payment or quota claim."""
from tests.contracts.historical_stages import stage_document
from tests.contracts.execution_closure_inventory import restore_pre_execution_closure_examples
from tests.contracts.player_performance_turn_inventory import restore_pre_player_turn_definitions
from tests.contracts.logical_character_erasure_inventory import restore_pre_logical_character_erasure_definitions
from tests.contracts.generation_adoption_inventory import GENERATION_ADOPTION_DEFS, without_generation_adoption_definitions, without_generation_adoption_public_operations
import copy
import hashlib
import json
from pathlib import Path
import unittest

import rfc8785
from jsonschema import Draft202012Validator, FormatChecker
from openapi_spec_validator import validate as validate_openapi
from scripts.dreamecho_generate import bundle_openapi, render_types
from tests.contracts.performance_generation_inventory import GENERATION_DEFS, GENERATION_ERROR_CODES, GENERATION_OPERATIONS
from tests.contracts.performance_account_inventory import ACCOUNT_DEFS, ACCOUNT_ERROR_CODES
from tests.contracts.performance_quote_inventory import QUOTE_DEFS, QUOTE_ERROR_CODES
from tests.contracts.performance_routing_inventory import ROUTING_DEFS
from tests.contracts.private_authored_choice_inventory import CHOICE_DEFS, restore_pre_choice_definitions
from tests.contracts.runtime_text_inventory import RUNTIME_TEXT_DEFS, without_runtime_text_definitions
from tests.contracts.author_runtime_inventory import AUTHOR_RUNTIME_DEFS, without_author_runtime_definitions
from tests.contracts.private_scene_transition_inventory import NEW_DEFS as SCENE_DEFS, restore_pre_scene_transition_definitions
from tests.contracts.private_public_consequence_inventory import NEW_DEFS as CONSEQUENCE_DEFS

ROOT = Path(__file__).resolve().parents[2]
EXAMPLES = ROOT / 'contracts/examples'
NEW_DEFS = {
    'PerformanceCapabilityKey', 'ExperienceModeKey', 'PerformanceLabelV1',
    'PerformanceModelV1', 'PerformanceRouteV1', 'PerformanceQuotaPolicyV1',
    'PerformanceOfferV1', 'ExperienceModeV1', 'SubscriptionOfferV1',
    'PerformancePolicyId', 'PerformancePolicyDefinitionV1',
    'PerformancePolicyMetadataV1', 'PerformancePolicySnapshotV1',
    'CreatePerformancePolicyRequest', 'UpdatePerformancePolicyRequest',
    'PerformancePolicyReceiptV1', 'PerformancePolicyWriteResultV1',
    'PerformancePolicyOriginalReadQueryV1', 'PerformancePolicyOriginalReadResultV1',
}
CAPABILITIES = [
    'chat_text', 'chat_tts', 'story_image', 'story_video', 'ugc_text', 'ugc_tags',
    'ugc_image', 'ugc_video', 'voice_clone', 'director_text', 'memory_extract',
    'memory_consolidate', 'embedding', 'moderation',
]
POLICY_ERROR_CODES = [
    'DREAMECHO_PERFORMANCE_POLICY_INVALID',
    'DREAMECHO_PERFORMANCE_POLICY_ETAG_CONFLICT',
    'DREAMECHO_PERFORMANCE_POLICY_ALREADY_EXISTS',
    'DREAMECHO_PERFORMANCE_POLICY_REVISION_EXHAUSTED',
]
MODES = ['quick_chat', 'deep_story', 'soul_mate']
CREATE_FINGERPRINT = 'SHA256(JCS({kind:"dreamecho.operations.performance_policy.create.v1",request:{definition}}))'
UPDATE_FINGERPRINT = 'SHA256(JCS({ifMatch,kind:"dreamecho.operations.performance_policy.update.v1",policyId,request:{definition}}))'


def fixture(name):
    return json.loads((EXAMPLES / 'accepted' / (name + '.json')).read_bytes())


def digest(value):
    return hashlib.sha256(rfc8785.dumps(value)).hexdigest()


class PerformancePolicyContracts(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.schema = json.loads((ROOT / 'contracts/json-schema/dreamecho.schema.json').read_bytes())
        cls.defs = cls.schema['$defs']
        cls.api = json.loads((ROOT / 'contracts/openapi/public.openapi.json').read_bytes())

    def validator(self, name):
        self.assertTrue(name in self.defs, 'missing canonical policy definition: ' + name)
        return Draft202012Validator({'$ref': '#/$defs/' + name, '$defs': self.defs}, format_checker=FormatChecker())

    def test_legacy_603_definitions_and_all_old_examples_remain_exact(self):
        historical_defs = restore_pre_player_turn_definitions(stage_document('856', 'schema')['$defs'])
        old = {name: body for name, body in restore_pre_choice_definitions(without_author_runtime_definitions(without_runtime_text_definitions(restore_pre_scene_transition_definitions(without_generation_adoption_definitions(restore_pre_logical_character_erasure_definitions(historical_defs)))))).items() if name not in NEW_DEFS | ACCOUNT_DEFS | QUOTE_DEFS | GENERATION_DEFS | ROUTING_DEFS}
        # Explicit additive inventories: four S2A, nine S2B and five D0 errors.
        old = copy.deepcopy(old)
        old['ErrorCode']['enum'] = [c for c in old['ErrorCode']['enum'] if c not in POLICY_ERROR_CODES + ACCOUNT_ERROR_CODES + QUOTE_ERROR_CODES + GENERATION_ERROR_CODES]
        self.assertEqual(len(old), 603)
        self.assertEqual(digest(old), '74b6d9b23842c1e854ed1b734c8572d9407a64f2b50f12409620a426e40ad476')
        index = stage_document('856', 'examples')
        cases = [case for case in restore_pre_execution_closure_examples(index['cases']) if case['schema'].split('/')[-1] not in NEW_DEFS | ACCOUNT_DEFS | QUOTE_DEFS | GENERATION_DEFS | ROUTING_DEFS | CHOICE_DEFS | CONSEQUENCE_DEFS | RUNTIME_TEXT_DEFS | AUTHOR_RUNTIME_DEFS | SCENE_DEFS | GENERATION_ADOPTION_DEFS]
        self.assertEqual(len(cases), 556)
        self.assertEqual(digest({'cases': cases}), '5ec4ba5158b5f05cb0486d96974161e8c2473745b8cf3d07963dab7cdd8ab8ad')
        files = {case['file']: hashlib.sha256((EXAMPLES / case['file']).read_bytes()).hexdigest() for case in cases}
        self.assertEqual(len(files), 556)
        self.assertEqual(digest(files), 'b8c5edb2bea655de0345d78f7bf6dec72a1ecdcab9e907f59bc06e2088ce80ef')

    def test_policy_error_evolution_is_additive_and_create_declares_preconditions(self):
        codes = self.defs['ErrorCode']['enum']
        pre_quote_codes = [code for code in stage_document('856', 'schema')['$defs']['ErrorCode']['enum'] if code not in QUOTE_ERROR_CODES + GENERATION_ERROR_CODES]
        self.assertEqual(pre_quote_codes[-13:], POLICY_ERROR_CODES + ACCOUNT_ERROR_CODES)
        self.assertEqual(len(codes), len(set(codes)))
        post = self.api['paths']['/api/dreamecho/v1/performance-policies']['post']
        self.assertIn('428', post['responses'])
        for code in POLICY_ERROR_CODES:
            self.assertTrue(self.validator('ErrorCode').is_valid(code))

    def test_exact_new_inventory_and_structural_examples(self):
        self.assertTrue(NEW_DEFS <= self.defs.keys(), sorted(NEW_DEFS - self.defs.keys()))
        index = json.loads((EXAMPLES / 'index.json').read_bytes())
        cases = [case for case in index['cases'] if case['schema'].split('/')[-1] in NEW_DEFS]
        self.assertGreaterEqual(sum(case['valid'] for case in cases), 21)
        self.assertGreaterEqual(sum(not case['valid'] for case in cases), 36)
        for case in cases:
            with self.subTest(file=case['file']):
                value = json.loads((EXAMPLES / case['file']).read_bytes())
                errors = list(self.validator(case['schema'].split('/')[-1]).iter_errors(value))
                self.assertEqual(not errors, case['valid'], '\n'.join(error.message for error in errors))

    def test_all_new_objects_are_closed_required_and_have_no_defaults(self):
        self.assertTrue(NEW_DEFS <= self.defs.keys())
        def visit(node):
            if isinstance(node, dict):
                self.assertNotIn('default', node)
                if isinstance(node.get('const'), str):
                    self.assertEqual(node.get('type'), 'string', 'Explicit type guards string constants across supported validators')
                if node.get('type') == 'object':
                    self.assertIs(node.get('additionalProperties'), False)
                    self.assertEqual(set(node['required']), set(node['properties']))
                for value in node.values(): visit(value)
            elif isinstance(node, list):
                for value in node: visit(value)
        for name in NEW_DEFS:
            visit(self.defs[name])
        for name in NEW_DEFS - {'PerformanceCapabilityKey', 'ExperienceModeKey', 'PerformancePolicyId', 'CreatePerformancePolicyRequest', 'UpdatePerformancePolicyRequest'}:
            source = fixture(name)
            valid = self.validator(name)
            if not isinstance(source, dict): continue
            self.assertTrue(valid.is_valid(source), name)
            for key in source:
                with self.subTest(schema=name, missing=key):
                    body = copy.deepcopy(source)
                    del body[key]
                    self.assertFalse(valid.is_valid(body))
            source['untrustedExtension'] = {'apiKey': 'not_allowed'}
            self.assertFalse(valid.is_valid(source), name)

    def test_capability_and_mode_axes_are_explicit_and_independent(self):
        self.assertEqual(self.defs.get('PerformanceCapabilityKey', {}).get('enum'), CAPABILITIES)
        self.assertEqual(self.defs.get('ExperienceModeKey', {}).get('enum'), MODES)
        policy = fixture('PerformancePolicyDefinitionV1')
        self.assertTrue(self.validator('PerformancePolicyDefinitionV1').is_valid(policy))
        self.assertEqual(set(item['capability'] for item in policy['models']), set(CAPABILITIES))
        by_key = {item['key']: item for item in policy['offers']}
        routes = {item['key']: item for item in policy['routes']}
        used_models = []
        for mode in policy['modes']:
            for field, capability in [('defaultTextOfferKey', 'chat_text'), ('defaultTtsOfferKey', 'chat_tts')]:
                offer = by_key[mode[field]]
                self.assertEqual(offer['capability'], capability)
                used_models.append(routes[offer['routeKey']]['primaryModelKey'])
        self.assertEqual(len(set(used_models)), 6)
        self.assertEqual(policy['subscriptions'][0]['grantedModeKeys'], MODES)

    def test_nullable_quota_fields_preserve_zero_without_coercion(self):
        source = fixture('PerformanceQuotaPolicyV1')
        valid = self.validator('PerformanceQuotaPolicyV1')
        for field in ['dailyHardLimit', 'monthlyHardLimit', 'dailyFreeLimit', 'monthlyFreeLimit']:
            for value in [None, 0, 1, 1000000000]:
                body = {**source, field: value}
                self.assertTrue(valid.is_valid(body), (field, value))
            for value in [-1, 1000000001, 0.5, False, '0']:
                self.assertFalse(valid.is_valid({**source, field: value}), (field, value))
        for field in ['modeKey', 'offerKey']:
            body = {**source, field: None}
            self.assertTrue(valid.is_valid(body))
            del body[field]
            self.assertFalse(valid.is_valid(body))

    def test_credit_units_labels_and_tokens_have_exact_bounds(self):
        model = fixture('PerformanceModelV1')
        valid = self.validator('PerformanceModelV1')
        for value in ['0', '9007199254740993', '999999999999999999']:
            self.assertTrue(valid.is_valid({**model, 'providerCostUpperBound': value}))
        for value in ['00', '-1', '1.0', '1e2', '', '1\n', '0\n', '1000000000000000000', 0, False, None]:
            self.assertFalse(valid.is_valid({**model, 'providerCostUpperBound': value}), value)
        for name, field in [('PerformanceOfferV1', 'fixedDiamondUnits')]:
            source = fixture(name)
            self.assertFalse(self.validator(name).is_valid({**source, field: '1\n'}))
        subscription = fixture('SubscriptionOfferV1')
        subscription['price']['minorUnits'] = '1\n'
        self.assertFalse(self.validator('SubscriptionOfferV1').is_valid(subscription))
        labels = self.validator('PerformanceLabelV1')
        for text in [' é ', 'e\u0301', '🌌' * 120, '\u2028x']:
            self.assertTrue(labels.is_valid({'en': text, 'zh': text}), repr(text))
        for text in ['', ' ', '\u00a0\u3000', 'a\n', '\x00', '\x7f', '🌌' * 121]:
            self.assertFalse(labels.is_valid({'en': text, 'zh': '有效'}), repr(text))
        for field, upper in [('maxInputTokens', 65536), ('maxOutputTokens', 32768)]:
            for value in [0, upper]: self.assertTrue(valid.is_valid({**model, field: value}))
            for value in [-1, upper + 1, False, 0.5]: self.assertFalse(valid.is_valid({**model, field: value}))
        with self.assertRaises(rfc8785.CanonicalizationError):
            rfc8785.dumps({'label': '\ud800'})

    def test_semantic_constraints_are_normative_not_false_schema_guarantees(self):
        policy = fixture('PerformancePolicyDefinitionV1Minimal')
        valid = self.validator('PerformancePolicyDefinitionV1')
        policy['modes'][1] = copy.deepcopy(policy['modes'][0])
        self.assertTrue(valid.is_valid(policy), 'key uniqueness belongs to semantic validation')
        quota = fixture('PerformanceQuotaPolicyV1')
        quota['scope'] = 'account_mode'
        self.assertTrue(self.validator('PerformanceQuotaPolicyV1').is_valid(quota), 'scope tuple belongs to semantic validation')
        route = fixture('PerformanceRouteV1')
        route['primaryModelKey'] = 'missing_model'
        self.assertTrue(self.validator('PerformanceRouteV1').is_valid(route), 'cross-reference resolution belongs to semantic validation')
        normative = self.defs['PerformancePolicyDefinitionV1']['x-dreamecho-policy']
        self.assertEqual(normative['semanticValidationOwner'], 'operations/domain')
        self.assertIs(normative['jsonSchemaEnforcesCrossReferences'], False)
        self.assertEqual(normative['collectionKeyUniqueness'], 'exact key, independently within each collection; modes contain each ExperienceModeKey exactly once')
        self.assertEqual(normative['configurationText'], 'Unicode scalar values; no C0 or DEL; no trim or Unicode normalization')
        self.assertTrue(normative['closedNoSecrets'])
        self.assertEqual(normative['budgets'], {'canonicalDefinitionBytes': 262144, 'requestBodyBytes': 270336, 'canonicalResponseBytes': 1048576, 'onExceeded': 'reject_whole_request_no_truncation'})

    def test_content_hash_strong_tag_and_exact_original_fingerprints(self):
        proof = fixture('PerformancePolicyWriteResultV1')
        definition = proof['snapshot']['definition']
        metadata = proof['snapshot']['metadata']
        self.assertTrue(self.validator('PerformancePolicyWriteResultV1').is_valid(proof))
        self.assertEqual('sha256:' + digest(definition), 'sha256:1ba286080ffe0c6cef40d69dd5846f369fb8636438c69fbc1f7d66f670806622')
        self.assertEqual(metadata['contentHash'], 'sha256:' + digest(definition))
        tag_input = {key: metadata[key] for key in ['policyId', 'revision', 'contentHash']}
        self.assertEqual(metadata['etag'], '"dreamecho-performance-policy-' + digest(tag_input) + '"')
        create = {'kind': 'dreamecho.operations.performance_policy.create.v1', 'request': {'definition': definition}}
        self.assertEqual(proof['receipt']['requestFingerprint'], 'sha256:' + digest(create))
        self.assertEqual(proof['receipt']['requestFingerprint'], 'sha256:8d07b5419eec39407725cb14ca9a39a08aed09d074e3b8e2a7f22dec28e74ba1')
        update = {'ifMatch': metadata['etag'], 'kind': 'dreamecho.operations.performance_policy.update.v1', 'policyId': metadata['policyId'], 'request': {'definition': definition}}
        changed = {**update, 'ifMatch': metadata['etag'] + 'x'}
        self.assertNotEqual(digest(update), digest(changed))
        policy = self.defs['PerformancePolicyDefinitionV1']['x-dreamecho-policy']
        self.assertEqual(policy['createRequestFingerprint'], CREATE_FINGERPRINT)
        self.assertEqual(policy['updateRequestFingerprint'], UPDATE_FINGERPRINT)
        result = self.defs['PerformancePolicyOriginalReadResultV1']['x-dreamecho-policy']
        self.assertIs(result['notLocatedAuthorizesRetry'], False)

    def test_four_operator_declarations_and_openapi_31_are_valid(self):
        base = '/api/dreamecho/v1/'
        cases = [
            ('performance-policies', 'post', 'createPerformancePolicy', 'CreatePerformancePolicyRequest', 'PerformancePolicyWriteResultV1', '201'),
            ('performance-policies/current', 'get', 'getCurrentPerformancePolicy', None, 'PerformancePolicySnapshotV1', '200'),
            ('performance-policies/{policyId}', 'put', 'updatePerformancePolicy', 'UpdatePerformancePolicyRequest', 'PerformancePolicyWriteResultV1', '200'),
            ('performance-policy-original-read-queries', 'post', 'readOriginalPerformancePolicyOperation', 'PerformancePolicyOriginalReadQueryV1', 'PerformancePolicyOriginalReadResultV1', '200'),
        ]
        for path, method, identity, request, response, success in cases:
            with self.subTest(path=path):
                self.assertTrue(base + path in self.api['paths'], 'missing policy declaration: ' + path)
                op = self.api['paths'][base + path][method]
                self.assertEqual(op['operationId'], identity)
                self.assertEqual(op['x-dreamecho-required-role'], 'OPERATOR')
                self.assertIn('401', op['responses'])
                self.assertIn('403', op['responses'])
                self.assertIn('409', op['responses'])
                self.assertIn('422', op['responses'])
                self.assertIn('503', op['responses'])
                if request:
                    self.assertEqual(op['requestBody']['content']['application/json']['schema']['$ref'], '../json-schema/dreamecho.schema.json#/$defs/' + request)
                self.assertEqual(op['responses'][success]['content']['application/json']['schema']['$ref'], '../json-schema/dreamecho.schema.json#/$defs/' + response)
                for value in op['responses'].values():
                    self.assertEqual(value['headers']['Cache-Control']['schema']['const'], 'no-store')
                if method == 'put':
                    match = [p for p in op['parameters'] if p['name'] == 'If-Match']
                    self.assertEqual(len(match), 1)
                    self.assertTrue(match[0]['required'])
                    self.assertIn('412', op['responses'])
                keys = [p for p in op['parameters'] if p['name'] == 'Idempotency-Key']
                self.assertEqual(len(keys), int(identity in {'createPerformancePolicy', 'updatePerformancePolicy'}))
                if identity == 'readOriginalPerformancePolicyOperation': self.assertTrue(op['x-dreamecho-read-only'])
        validate_openapi(bundle_openapi(self.api, self.schema))

    def test_generator_can_render_new_closed_types_without_writing_outputs(self):
        self.assertTrue(NEW_DEFS <= self.defs.keys())
        ts, py = render_types({'$defs': self.defs})
        for name in NEW_DEFS:
            self.assertIn(name, ts)
            self.assertIn(name, py)


if __name__ == '__main__':
    unittest.main()
