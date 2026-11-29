"""AUTHOR generation wire; actual readiness, sources and terminal authority are Core-owned."""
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
from tests.contracts.performance_generation_inventory import (
    GENERATION_DEFS, GENERATION_ERROR_CODES, GENERATION_OPERATIONS, GENERATION_BASELINE,
)
from tests.contracts.performance_routing_inventory import ROUTING_DEFS
from tests.contracts.private_authored_choice_inventory import CHOICE_DEFS, restore_pre_choice_definitions
from tests.contracts.runtime_text_inventory import RUNTIME_TEXT_DEFS, without_runtime_text_definitions
from tests.contracts.author_runtime_inventory import AUTHOR_RUNTIME_DEFS, without_author_runtime_definitions
from tests.contracts.private_scene_transition_inventory import NEW_DEFS as SCENE_DEFS, restore_pre_scene_transition_definitions
from tests.contracts.private_public_consequence_inventory import NEW_DEFS as CONSEQUENCE_DEFS

ROOT = Path(__file__).resolve().parents[2]
EXAMPLES = ROOT / 'contracts/examples'


def digest(value):
    return hashlib.sha256(rfc8785.dumps(value)).hexdigest()


def H(value):
    return 'sha256:' + digest(value)


class PerformanceGenerationContracts(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.schema = json.loads((ROOT / 'contracts/json-schema/dreamecho.schema.json').read_bytes())
        cls.defs = cls.schema['$defs']
        cls.api = json.loads((ROOT / 'contracts/openapi/public.openapi.json').read_bytes())
        cls.index = json.loads((EXAMPLES / 'index.json').read_bytes())

    def require_defs(self):
        self.assertTrue(GENERATION_DEFS <= self.defs.keys(), 'missing AUTHOR generation definitions: ' + repr(sorted(GENERATION_DEFS - self.defs.keys())))

    def fixture(self, name):
        self.require_defs()
        path = EXAMPLES / 'accepted' / (name + '.json')
        self.assertTrue(path.is_file(), 'missing generation fixture: ' + name)
        return json.loads(path.read_bytes())

    def validator(self, name):
        self.require_defs()
        return Draft202012Validator({'$ref': '#/$defs/' + name, '$defs': self.defs}, format_checker=FormatChecker())

    def test_pre_d1_688_definitions_999_fixture_bytes_and_66_public_operations_remain_exact(self):
        historical_defs = restore_pre_player_turn_definitions(stage_document('856', 'schema')['$defs'])
        old = copy.deepcopy({name: value for name, value in restore_pre_choice_definitions(without_author_runtime_definitions(without_runtime_text_definitions(restore_pre_scene_transition_definitions(without_generation_adoption_definitions(restore_pre_logical_character_erasure_definitions(historical_defs)))))).items() if name not in GENERATION_DEFS | ROUTING_DEFS})
        old['ErrorCode']['enum'] = [code for code in old['ErrorCode']['enum'] if code not in GENERATION_ERROR_CODES]
        self.assertEqual(len(old), 688)
        self.assertEqual(digest(old), GENERATION_BASELINE['definitions'])
        cases = [case for case in restore_pre_execution_closure_examples(stage_document('856', 'examples')['cases']) if case['schema'].split('/')[-1] not in GENERATION_DEFS | ROUTING_DEFS | CHOICE_DEFS | CONSEQUENCE_DEFS | RUNTIME_TEXT_DEFS | AUTHOR_RUNTIME_DEFS | SCENE_DEFS | GENERATION_ADOPTION_DEFS]
        self.assertEqual(len(cases), 999)
        self.assertEqual(digest({**stage_document('856', 'examples'), 'cases': cases}), GENERATION_BASELINE['index'])
        raw = {case['file']: hashlib.sha256((EXAMPLES / case['file']).read_bytes()).hexdigest() for case in cases}
        self.assertEqual(digest(raw), GENERATION_BASELINE['files'])
        old_api = without_generation_adoption_public_operations(stage_document('856', 'public'))
        for path, *_ in GENERATION_OPERATIONS:
            old_api['paths'].pop('/api/dreamecho/v1/' + path, None)
        self.assertEqual(digest(old_api), GENERATION_BASELINE['api'])

    def test_exact_60_additions_and_all_indexed_examples(self):
        historical_defs = restore_pre_player_turn_definitions(stage_document('856', 'schema')['$defs'])
        self.require_defs()
        self.assertEqual(len(GENERATION_DEFS), 60)
        self.assertEqual(len(historical_defs) - len(ROUTING_DEFS) - len(CHOICE_DEFS) - len(CONSEQUENCE_DEFS) - len(RUNTIME_TEXT_DEFS) - len(AUTHOR_RUNTIME_DEFS) - len(SCENE_DEFS) - len(GENERATION_ADOPTION_DEFS), 748)
        cases = [case for case in self.index['cases'] if case['schema'].split('/')[-1] in GENERATION_DEFS]
        self.assertEqual({case['schema'].split('/')[-1] for case in cases if case['valid']}, GENERATION_DEFS)
        self.assertGreaterEqual(sum(not case['valid'] for case in cases), 200)
        for case in cases:
            with self.subTest(file=case['file']):
                self.assertEqual(self.validator(case['schema'].split('/')[-1]).is_valid(json.loads((EXAMPLES / case['file']).read_bytes())), case['valid'])

    def test_all_objects_closed_all_fields_required_typed_constants_no_defaults(self):
        self.require_defs()
        def walk(value):
            if isinstance(value, dict):
                self.assertNotIn('default', value)
                if 'const' in value:
                    expected = 'boolean' if isinstance(value['const'], bool) else 'integer' if isinstance(value['const'], int) else 'string'
                    self.assertEqual(value.get('type'), expected)
                if value.get('type') == 'object':
                    self.assertIs(value.get('additionalProperties'), False)
                    self.assertEqual(set(value['required']), set(value['properties']))
                for key, child in value.items():
                    if not key.startswith('x-'): walk(child)
            elif isinstance(value, list):
                for child in value: walk(child)
        for name in GENERATION_DEFS:
            walk(self.defs[name])
            value = self.fixture(name)
            valid = self.validator(name)
            for bad in [None, False, 0, [], '']:
                self.assertFalse(valid.is_valid(bad), (name, repr(bad)))
            if isinstance(value, dict):
                self.assertFalse(valid.is_valid({**value, 'providerOptions': {'key': 'secret'}}), name)
                for key in value:
                    changed = copy.deepcopy(value); del changed[key]
                    self.assertFalse(valid.is_valid(changed), (name, key))

    def test_active_input_and_task_reject_world_media_and_internal_capabilities(self):
        request = self.fixture('CreateAuthoringPerformanceOperationRequestV1')
        valid = self.validator('CreateAuthoringPerformanceOperationRequestV1')
        for body in [{'kind': 'world_turn', 'intent': {'type': 'say', 'text': 'x'}}, {'kind': 'voice_clone', 'transcript': ''}, {'kind': 'derived_speech', 'text': 'x'}]:
            self.assertFalse(valid.is_valid({**request, 'input': body}))
        task = self.fixture('PerformanceAuthorRetailTaskV1')
        for capability in ['chat_text', 'chat_tts', 'story_image', 'ugc_image', 'ugc_video', 'voice_clone', 'embedding']:
            bad = copy.deepcopy(task); bad['selection']['capability'] = capability
            self.assertFalse(self.validator('PerformanceAuthorRetailTaskV1').is_valid(bad), capability)
        bad = copy.deepcopy(task); bad['selection']['modeKey'] = 'quick_chat'
        self.assertFalse(self.validator('PerformanceAuthorRetailTaskV1').is_valid(bad))
        bad = copy.deepcopy(task); bad['parameters'] = json.loads((EXAMPLES / 'accepted/PerformanceImageParametersV1.json').read_bytes())
        self.assertFalse(self.validator('PerformanceAuthorRetailTaskV1').is_valid(bad))

    def test_input_preserves_unicode_empty_reference_array_and_whole_bounds(self):
        value = self.fixture('PerformanceAuthorInstructionInputV1')
        valid = self.validator('PerformanceAuthorInstructionInputV1')
        for instruction in ['é', 'e\u0301', '🌌\n0 false null', ' ']:
            self.assertTrue(valid.is_valid({**value, 'instruction': instruction, 'referenceSources': []}))
        for instruction in ['', 'x' * 65537, None, False, 0]:
            self.assertFalse(valid.is_valid({**value, 'instruction': instruction}))
        source = self.fixture('PerformanceGenerationSourceReferenceV1')
        self.assertTrue(valid.is_valid({**value, 'referenceSources': [source] * 16}))
        self.assertFalse(valid.is_valid({**value, 'referenceSources': [source] * 17}))

    def test_new_generation_source_identity_has_exact_four_fields_and_own_prefix(self):
        source = self.fixture('PerformanceGenerationSourceReferenceV1')
        self.assertEqual(set(source), {'ownerScopeHash', 'sourceId', 'sourceRevision', 'contentHash'})
        self.assertTrue(source['sourceId'].startswith('de_gensource_'))
        for field in ['operationId', 'kind', 'canonicalBytes', 'governanceEpoch', 'privateBody', 'scope']:
            self.assertFalse(self.validator('PerformanceGenerationSourceReferenceV1').is_valid({**source, field: 'hidden'}))
        bad = {**source, 'sourceId': source['sourceId'].replace('de_gensource_', 'de_source_')}
        self.assertFalse(self.validator('PerformanceGenerationSourceReferenceV1').is_valid(bad))

    def test_exact_decimal_conservation_fields_and_strict_controls(self):
        money = self.fixture('PerformanceMoneyStateV1')
        valid = self.validator('PerformanceMoneyStateV1')
        for value in ['0', '9007199254740993', '999999999999999999']:
            self.assertTrue(valid.is_valid({**money, 'heldUnits': value}))
        for value in ['00', '-1', '1.0', '1e2', '1000000000000000000', '1\n', 1, False, None]:
            self.assertFalse(valid.is_valid({**money, 'heldUnits': value}), repr(value))
        for name in ['PerformanceOwnerOperationId', 'PerformanceGenerationSourceId', 'PerformanceAdmissionTagV1', 'PerformanceTerminalTagV1']:
            sample = self.fixture(name)
            for suffix in ['\n', '\r', '\x00', '\x7f']:
                self.assertFalse(self.validator(name).is_valid(sample + suffix), (name, repr(suffix)))

    def test_quota_two_windows_256_keys_and_unit_counters(self):
        state = self.fixture('PerformanceAcceptedQuotaStateV1')
        valid = self.validator('PerformanceAcceptedQuotaStateV1')
        for value in [0, 256]: self.assertTrue(valid.is_valid({**state, 'hardLogicalKeyCount': value}))
        for value in [-1, 257, False, '1']: self.assertFalse(valid.is_valid({**state, 'hardLogicalKeyCount': value}))
        for rows in [[], state['windows'][:1], state['windows'] * 2]: self.assertFalse(valid.is_valid({**state, 'windows': rows}))
        window = self.fixture('PerformanceAcceptedQuotaWindowStateV1')
        for field in ['freeHeld', 'freeUsed', 'freeReleased']:
            self.assertFalse(self.validator('PerformanceAcceptedQuotaWindowStateV1').is_valid({**window, field: 2}))

    def test_bodyless_original_goldens_reconstruct_input_binding_and_receipt(self):
        for suffix in ['', 'Tags', 'Aborted']:
            result = self.fixture('PerformanceAdmissionWriteResultV1' + suffix)
            admission = result['admission']; body = admission['body']; binding = body['binding']; receipt = result['receipt']
            envelope = {key: binding[key] for key in ['ownerScopeHash', 'clientMessageId', 'acceptance', 'task']}
            self.assertEqual(receipt['requestFingerprint'], H({'kind': 'dreamecho.authoring_performance_operation.create.v1', 'targetId': binding['targetId'], 'request': envelope}))
            self.assertIs(binding['clientMessageId'], None)
            self.assertNotIn('input', binding)
            self.assertEqual(admission['metadata']['contentHash'], H(body))
            self.assertEqual(admission['metadata']['tag'], '"de-perfadmit-v1-' + digest(body) + '"')
            self.assertEqual(receipt['admissionContentHash'], H(body))
            self.assertEqual(receipt['admissionTag'], admission['metadata']['tag'])
            self.assertEqual(binding['acceptance']['taskHash'], H(binding['task']))
            self.assertEqual(body['inputSource']['contentHash'], binding['task']['inputHash'])
            changed = copy.deepcopy(envelope); changed['task']['inputHash'] = 'sha256:' + 'f' * 64
            self.assertNotEqual(receipt['requestFingerprint'], H({'kind': 'dreamecho.authoring_performance_operation.create.v1', 'targetId': binding['targetId'], 'request': changed}))

    def test_positive_negative_terminals_preserve_zero_and_original_windows(self):
        for suffix, phase in [('', 'COMMITTED'), ('Aborted', 'ABORTED')]:
            terminal = self.fixture('PerformanceTerminalV1' + suffix)
            body = terminal['body']; funding = body['funding']; money = funding['money']
            self.assertEqual(terminal['metadata']['contentHash'], H(body))
            self.assertEqual(terminal['metadata']['tag'], '"de-perfterm-v1-' + digest(body) + '"')
            self.assertEqual(funding['phase'], phase)
            self.assertEqual(int(money['reservedUnits']), sum(int(money[key]) for key in ['heldUnits', 'capturedUnits', 'releasedUnits']))
            self.assertEqual(money['heldUnits'], '0')
            self.assertEqual([row['kind'] for row in funding['quota']['windows']], ['day', 'month'])
            for row in funding['quota']['windows']:
                self.assertEqual(sum(row[key] for key in ['hardHeld', 'hardUsed', 'hardReleased']), funding['quota']['hardLogicalKeyCount'])
                self.assertEqual(sum(row[key] for key in ['freeHeld', 'freeUsed', 'freeReleased']), 0)
        result = self.fixture('PerformanceGeneratedResultReferenceV1')
        for kind in ['image', 'video', 'audio', 'voice_profile']:
            self.assertFalse(self.validator('PerformanceGeneratedResultReferenceV1').is_valid({**result, 'kind': kind}))

    def test_author_wallet_absence_never_fabricates_wallet_identity(self):
        absent = self.fixture('PerformanceAuthorWalletV1')
        self.assertEqual(absent, {'kind': 'absent', 'creditUnit': 'dreamecho_credit', 'postedBalance': '0', 'availableUnits': '0', 'heldUnits': '0', 'revision': 0})
        wallet = json.loads((EXAMPLES / 'accepted/Wallet.json').read_bytes())
        valid = self.validator('PerformanceAuthorWalletV1')
        self.assertTrue(valid.is_valid({'kind': 'existing', 'wallet': wallet}))
        self.assertFalse(valid.is_valid({**absent, 'walletId': wallet['walletId']}))
        self.assertFalse(valid.is_valid({**absent, 'availableUnits': '1'}))

    def test_text_tags_result_body_is_separate_and_fully_hash_bound(self):
        for suffix in ['', 'Tags']:
            body = self.fixture('PerformanceAuthorResultBodyV1' + suffix)
            self.assertEqual(H(body['payload']), body['result']['contentHash'])
            self.assertEqual(H(body['payload']), body['result']['source']['contentHash'])
            self.assertEqual(len(rfc8785.dumps(body['payload'])), body['result']['canonicalBytes'])
        self.assertTrue(self.validator('PerformanceAuthorTagsResultV1').is_valid({'kind': 'tags', 'tags': []}))
        for tags in [['x'] * 17, ['x' * 41], [None], [0], [False], [''], ['x', 'x']]:
            self.assertFalse(self.validator('PerformanceAuthorTagsResultV1').is_valid({'kind': 'tags', 'tags': tags}))

    def test_cancellation_original_reconstructs_exact_request_and_never_accepts_signed_success(self):
        result = self.fixture('PerformanceCancellationWriteResultV1')
        decision = result['decision']; body = decision['body']; receipt = result['receipt']
        expected = H({'kind': 'dreamecho.authoring_performance_operation.cancel.v1', 'operationId': body['operationId'], 'request': body['request']})
        self.assertEqual(receipt['requestFingerprint'], expected)
        self.assertEqual(decision['metadata']['contentHash'], H(body))
        self.assertEqual(receipt['decisionTag'], '"de-perfcancel-v1-' + digest(body) + '"')
        request = self.fixture('RequestAuthoringPerformanceCancellationV1')
        self.assertFalse(self.validator('RequestAuthoringPerformanceCancellationV1').is_valid({**request, 'committed': False}))
        self.assertFalse(self.validator('RequestAuthoringPerformanceCancellationV1').is_valid({**request, 'reason': 'provider_timeout'}))
        query = self.fixture('PerformanceAdmissionOriginalReadQueryV1')
        self.assertFalse(self.validator('PerformanceAdmissionOriginalReadQueryV1').is_valid({**query, 'operationType': 'performance_turn.create'}))

    def test_readiness_version_clock_and_finite_truthful_status_projection(self):
        ready = self.fixture('PerformanceGenerationReadinessV1')
        body = ready['body']
        version = {key: body[key] for key in ['ownerScopeHash', 'catalogTag', 'entitlementRevision', 'preferenceTag', 'capabilities']}
        self.assertEqual(body['readinessVersion'], H({'kind': 'dreamecho.authoring.performance.readiness.v1', **version}))
        self.assertEqual(ready['metadata']['contentHash'], H(body))
        self.assertEqual([row['capability'] for row in body['capabilities']], ['ugc_text', 'ugc_tags'])
        available = self.fixture('PerformanceGenerationOfferAvailabilityV1')
        self.assertFalse(available['available'])
        valid = self.validator('PerformanceGenerationOfferAvailabilityV1')
        self.assertTrue(valid.is_valid({'available': True, 'executionKind': 'synthetic_fixture', 'reason': None}))
        for malformed in [{'available': True, 'executionKind': None, 'reason': None}, {'available': False, 'executionKind': 'production', 'reason': 'execution_not_configured'}, {'available': False, 'executionKind': None, 'reason': None}, {'available': False, 'executionKind': None, 'reason': 'raw_provider_error'}]:
            self.assertFalse(valid.is_valid(malformed))
        self.assertFalse(valid.is_valid({**available, 'providerKey': 'secret'}))

    def test_result_envelope_has_bounded_727_byte_ascii_metadata_not_arbitrary_labels(self):
        body = self.fixture('PerformanceAuthorResultBodyV1')
        body['operationId'] = 'de_perfop_' + 'z' * 26
        body['admissionContentHash'] = body['terminalContentHash'] = 'sha256:' + 'f' * 64
        body['result'] = {'resultId': 'de_perfresult_' + 'z' * 26, 'kind': 'text',
            'source': {'ownerScopeHash': 'sha256:' + 'f' * 64, 'sourceId': 'de_gensource_' + 'z' * 26, 'sourceRevision': 9007199254740991, 'contentHash': 'sha256:' + 'f' * 64},
            'contentHash': 'sha256:' + 'f' * 64, 'canonicalBytes': 1048576}
        self.assertTrue(self.validator('PerformanceAuthorResultBodyV1').is_valid(body))
        self.assertEqual(len(rfc8785.dumps(body)) - len(rfc8785.dumps(body['payload'])), 727)
        policy = self.defs['PerformanceAuthorResultBodyV1']['x-dreamecho-policy']
        self.assertEqual(policy['canonicalResultBytes'], 1048576)
        self.assertEqual(policy['responseBytes'], 1052672)
        self.assertEqual(policy['maximumMetadataOverheadBytes'], 727)

    def test_semantic_identity_conservation_source_and_readiness_rules_not_falsely_schema_claimed(self):
        funding = self.fixture('PerformanceFundingStateV1'); funding['money']['heldUnits'] = '9'
        self.assertTrue(self.validator('PerformanceFundingStateV1').is_valid(funding), 'cross-field conservation requires semantic authority')
        for name in ['PerformanceAdmissionV1', 'PerformanceTerminalV1', 'PerformanceGenerationReadinessV1']:
            policy = self.defs[name]['x-dreamecho-policy']
            self.assertIs(policy['jsonSchemaEnforcesCrossReferences'], False)
            self.assertIs(policy['closedNoSecrets'], True)
        self.assertEqual(self.defs['CreateAuthoringPerformanceOperationRequestV1']['x-dreamecho-policy']['budgets']['rawRequestBodyBytes'], 278528)

    def test_nine_author_operations_use_exact_canonical_refs_and_independent_stream_caps(self):
        self.require_defs()
        ref = '../json-schema/dreamecho.schema.json#/$defs/'
        for path, method, identity, role, request, response, status in GENERATION_OPERATIONS:
            operation = self.api['paths']['/api/dreamecho/v1/' + path][method]
            self.assertEqual((operation['operationId'], operation['x-dreamecho-required-role']), (identity, role))
            self.assertEqual(role, 'AUTHOR')
            if request: self.assertEqual(operation['requestBody']['content']['application/json']['schema'], {'$ref': ref + request})
            else: self.assertNotIn('requestBody', operation)
            self.assertEqual(operation['responses'][status]['content']['application/json']['schema'], {'$ref': ref + response})
            parameters = {entry['name']: entry for entry in operation['parameters']}
            self.assertEqual('Idempotency-Key' in parameters, identity in {'createAuthoringPerformanceOperation', 'requestAuthoringPerformanceCancellation'})
            self.assertNotIn('If-Match', parameters)
            if '{operationId}' in path: self.assertEqual(parameters['operationId']['schema'], {'$ref': ref + 'PerformanceOwnerOperationId'})
            budget = operation['x-dreamecho-performance-generation-budgets']
            self.assertEqual(budget['requestBodyBytes'], 278528 if identity == 'createAuthoringPerformanceOperation' else 4096 if request else 0)
            self.assertEqual(budget['responseBytes'], 1052672 if identity == 'readAuthoringPerformanceResultBody' else 4096 if identity == 'getAuthoringPerformanceWallet' else 262144)
            for value in operation['responses'].values():
                self.assertNotIn('ETag', value['headers'])
                self.assertEqual(value['headers']['Cache-Control']['schema']['const'], 'no-store')
        validate_openapi(bundle_openapi(self.api, self.schema))

    def test_additive_errors_keep_legacy_insufficient_422_expiry_409_and_body_410(self):
        self.require_defs()
        self.assertEqual(stage_document('856', 'schema')['$defs']['ErrorCode']['enum'][-4:], GENERATION_ERROR_CODES)
        self.assertEqual(len(self.defs['ErrorCode']['enum']), len(set(self.defs['ErrorCode']['enum'])))
        operation = self.api['paths']['/api/dreamecho/v1/authoring-performance-operations']['post']
        self.assertEqual(operation['x-dreamecho-generation-error-statuses']['DREAMECHO_COMMERCE_INSUFFICIENT_CREDITS'], 422)
        self.assertEqual(operation['x-dreamecho-generation-error-statuses']['DREAMECHO_PERFORMANCE_QUOTE_EXPIRED'], 409)
        self.assertEqual(operation['responses']['410']['content']['application/json']['schema'], {'$ref': '../json-schema/dreamecho.schema.json#/$defs/ProblemDetails'})
        read = self.api['paths']['/api/dreamecho/v1/authoring-performance-result-body-read-queries']['post']
        self.assertIn('410', read['responses'])
        for path, method, identity, *_ in GENERATION_OPERATIONS:
            if identity not in {'createAuthoringPerformanceOperation', 'readAuthoringPerformanceResultBody'}:
                self.assertNotIn('410', self.api['paths']['/api/dreamecho/v1/' + path][method]['responses'], 'Financial originals remain readable after governed body erasure')

    def test_generator_renders_new_types_and_bundles_without_generated_output_writes(self):
        self.require_defs()
        ts, py = render_types(self.schema)
        for name in GENERATION_DEFS:
            self.assertIn(name, ts)
            self.assertIn(name, py)
        bundle = bundle_openapi(self.api, self.schema)
        self.assertEqual(len(bundle['paths']), len(self.api['paths']))


if __name__ == '__main__':
    unittest.main()
