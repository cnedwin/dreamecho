"""D0 quotation wire contracts; runtime money/quota authority remains server-owned."""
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
from tests.contracts.performance_quote_inventory import QUOTE_DEFS, QUOTE_ERROR_CODES, QUOTE_OPERATIONS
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

class PerformanceQuoteContracts(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.schema = json.loads((ROOT / 'contracts/json-schema/dreamecho.schema.json').read_bytes())
        cls.defs = cls.schema['$defs']
        cls.api = json.loads((ROOT / 'contracts/openapi/public.openapi.json').read_bytes())
        cls.index = json.loads((EXAMPLES / 'index.json').read_bytes())

    def require_defs(self):
        self.assertTrue(QUOTE_DEFS <= self.defs.keys(), 'missing quote definitions: ' + repr(sorted(QUOTE_DEFS - self.defs.keys())))

    def fixture(self, name):
        self.require_defs()
        path = EXAMPLES / 'accepted' / (name + '.json')
        self.assertTrue(path.is_file(), 'missing quote fixture: ' + name)
        return json.loads(path.read_bytes())

    def validator(self, name):
        self.require_defs()
        return Draft202012Validator({'$ref': '#/$defs/' + name, '$defs': self.defs}, format_checker=FormatChecker())

    def test_pre_d0_662_definitions_806_examples_and_61_public_operations_remain_exact(self):
        historical_defs = restore_pre_player_turn_definitions(stage_document('856', 'schema')['$defs'])
        old = copy.deepcopy({name: body for name, body in restore_pre_choice_definitions(without_author_runtime_definitions(without_runtime_text_definitions(restore_pre_scene_transition_definitions(without_generation_adoption_definitions(restore_pre_logical_character_erasure_definitions(historical_defs)))))).items() if name not in QUOTE_DEFS | GENERATION_DEFS | ROUTING_DEFS})
        old['ErrorCode']['enum'] = [code for code in old['ErrorCode']['enum'] if code not in QUOTE_ERROR_CODES + GENERATION_ERROR_CODES]
        self.assertEqual(len(old), 662)
        self.assertEqual(digest(old), '7ba5687b8b479cf1babb1139b6f6a32433b7eb51f958153e3aad673593a14f36')
        cases = [case for case in restore_pre_execution_closure_examples(stage_document('856', 'examples')['cases']) if case['schema'].split('/')[-1] not in QUOTE_DEFS | GENERATION_DEFS | ROUTING_DEFS | CHOICE_DEFS | CONSEQUENCE_DEFS | RUNTIME_TEXT_DEFS | AUTHOR_RUNTIME_DEFS | SCENE_DEFS | GENERATION_ADOPTION_DEFS]
        self.assertEqual(len(cases), 806)
        self.assertEqual(digest({**stage_document('856', 'examples'), 'cases': cases}), 'e64618fe75dc906833273d3cf0bfc3090932def0c56f8752d78dcf82b05617a6')
        files = {case['file']: hashlib.sha256((EXAMPLES / case['file']).read_bytes()).hexdigest() for case in cases}
        self.assertEqual(digest(files), '8cfb4cf1c92a7d12ef13f74808b9569ad32d871dd4e42bdb02e0d1386a5c4786')
        old_api = without_generation_adoption_public_operations(stage_document('856', 'public'))
        for path, *_ in QUOTE_OPERATIONS:
            old_api['paths'].pop('/api/dreamecho/v1/' + path, None)
        for path, *_ in GENERATION_OPERATIONS: old_api['paths'].pop('/api/dreamecho/v1/' + path, None)
        self.assertEqual(digest(old_api), '41390b73ac830112a3e2026d26966fdb0c130931c5f4227e900740c21f3befdf')

    def test_exact_26_quote_definitions_and_all_indexed_fixtures(self):
        historical_defs = restore_pre_player_turn_definitions(stage_document('856', 'schema')['$defs'])
        self.require_defs()
        self.assertEqual(len(QUOTE_DEFS), 26)
        self.assertEqual(len(historical_defs) - len(GENERATION_DEFS) - len(ROUTING_DEFS) - len(CHOICE_DEFS) - len(CONSEQUENCE_DEFS) - len(RUNTIME_TEXT_DEFS) - len(AUTHOR_RUNTIME_DEFS) - len(SCENE_DEFS) - len(GENERATION_ADOPTION_DEFS), 688)
        cases = [case for case in self.index['cases'] if case['schema'].split('/')[-1] in QUOTE_DEFS]
        self.assertEqual({case['schema'].split('/')[-1] for case in cases if case['valid']}, QUOTE_DEFS)
        self.assertGreaterEqual(sum(not case['valid'] for case in cases), 100)
        for case in cases:
            with self.subTest(file=case['file']):
                value = json.loads((EXAMPLES / case['file']).read_bytes())
                self.assertEqual(self.validator(case['schema'].split('/')[-1]).is_valid(value), case['valid'])

    def test_all_quote_objects_closed_required_and_constants_explicitly_typed(self):
        self.require_defs()
        def visit(value):
            if isinstance(value, dict):
                self.assertNotIn('default', value)
                if 'const' in value:
                    kind = 'boolean' if isinstance(value['const'], bool) else 'integer' if isinstance(value['const'], int) else 'string'
                    self.assertEqual(value.get('type'), kind)
                if value.get('type') == 'object':
                    self.assertIs(value.get('additionalProperties'), False)
                    self.assertEqual(set(value['required']), set(value['properties']))
                if '$ref' in value:
                    self.assertNotIn(value['$ref'].split('/')[-1], {'PerformanceOwnerOperationId', 'PerformanceReservationAnchorV1', 'PerformanceQuoteAcceptanceV1'})
                for key, child in value.items():
                    if not key.startswith('x-'):
                        visit(child)
            elif isinstance(value, list):
                for child in value: visit(child)
        for name in QUOTE_DEFS:
            visit(self.defs[name])
            value = self.fixture(name)
            valid = self.validator(name)
            self.assertFalse(valid.is_valid(None))
            if isinstance(value, dict):
                for key in value:
                    missing = copy.deepcopy(value); del missing[key]
                    self.assertFalse(valid.is_valid(missing), (name, key))
                self.assertFalse(valid.is_valid({**value, 'hiddenProviderOptions': {'apiKey': 'secret'}}), name)

    def test_quantity_and_independent_parameter_bounds(self):
        task = self.fixture('PerformanceRetailTaskV1')
        for value in [0, 2, False, '1', None, 1.5]:
            self.assertFalse(self.validator('PerformanceRetailTaskV1').is_valid({**task, 'quantity': value}), repr(value))
        for value in [0, 262145, False, '1']:
            self.assertFalse(self.validator('PerformanceRetailTaskV1').is_valid({**task, 'inputCanonicalBytes': value}))
        for value in [1, 262144]:
            self.assertTrue(self.validator('PerformanceRetailTaskV1').is_valid({**task, 'inputCanonicalBytes': value}))
        tests = [
            ('PerformanceTextParametersV1', 'maxOutputTokens', [1, 32768], [0, 32769, False]),
            ('PerformanceTagParametersV1', 'maxTags', [1, 16], [0, 17, False]),
            ('PerformanceTagParametersV1', 'maxTagCharacters', [40], [39, 41, False]),
            ('PerformanceSpeechParametersV1', 'maxDurationMs', [1, 120000], [0, 120001]),
            ('PerformanceImageParametersV1', 'width', [256, 2048], [255, 257, 2112]),
            ('PerformanceVideoParametersV1', 'width', [256, 1920], [255, 257, 1936]),
            ('PerformanceVideoParametersV1', 'durationMs', [1000, 10000], [999, 10001]),
            ('PerformanceVideoParametersV1', 'framesPerSecond', [24, 30], [25, False]),
            ('PerformanceVoiceCloneParametersV1', 'maxSampleDurationMs', [1, 120000], [0, 120001]),
        ]
        for name, field, accepted, rejected in tests:
            sample = self.fixture(name)
            for value in accepted:
                self.assertTrue(self.validator(name).is_valid({**sample, field: value}), (name, field, value))
            for value in rejected:
                self.assertFalse(self.validator(name).is_valid({**sample, field: value}), (name, field, value))

    def test_exact_decimal_money_and_single_credit_diamond_alias(self):
        source = self.fixture('PerformanceRetailPriceV1')
        for field in ['retailBaseUnits', 'chargeUnits']:
            for value in ['0', '9007199254740993', '999999999999999999']:
                self.assertTrue(self.validator('PerformanceRetailPriceV1').is_valid({**source, field: value}))
            for value in ['00', '-1', '1.0', '1e2', '1\n', '0\r', '1000000000000000000', 1, False, None]:
                self.assertFalse(self.validator('PerformanceRetailPriceV1').is_valid({**source, field: value}), (field, repr(value)))
        for field, invalid in [('creditUnit', 'USD'), ('displayUnit', 'credit'), ('creditUnitsPerDisplayUnit', '2'), ('creditUnitsPerDisplayUnit', 1), ('chargeKind', 'provider_cost')]:
            self.assertFalse(self.validator('PerformanceRetailPriceV1').is_valid({**source, field: invalid}))

    def test_safe_quota_counters_preserve_zero_and_null(self):
        source = self.fixture('PerformanceQuoteQuotaWindowV1')
        for field in ['hardRemaining', 'freeRemaining']:
            for value in [None, 0, 9007199254740991]:
                self.assertTrue(self.validator('PerformanceQuoteQuotaWindowV1').is_valid({**source, field: value}))
            for value in [-1, 9007199254740992, False, '0', 0.5]:
                self.assertFalse(self.validator('PerformanceQuoteQuotaWindowV1').is_valid({**source, field: value}))
        quota = self.fixture('PerformanceQuoteQuotaSnapshotV1')
        for rows in [[], quota['windows'][:1], quota['windows'] + quota['windows'][:1]]:
            self.assertFalse(self.validator('PerformanceQuoteQuotaSnapshotV1').is_valid({**quota, 'windows': rows}))

    def test_closed_source_editor_and_voice_right_declarations(self):
        source = self.fixture('PerformanceEditorTargetV1')
        self.assertFalse(self.validator('PerformanceEditorTargetV1').is_valid({**source, 'trusted': True}))
        for kind in ['character_asset', 'world_draft', 'scratch']:
            name = 'PerformanceEditorTargetV1' + {'character_asset': 'Character', 'world_draft': 'World', 'scratch': ''}[kind]
            self.assertTrue(self.validator('PerformanceEditorTargetV1').is_valid(self.fixture(name)))
        samples = self.fixture('PerformanceVoiceCloneParametersV1')
        asset = samples['sampleAssetIds'][0]
        for values in [[], [asset] * 2, [asset] * 5]:
            self.assertFalse(self.validator('PerformanceVoiceCloneParametersV1').is_valid({**samples, 'sampleAssetIds': values}))
        for field in ['voiceGrantId']:
            speech = self.fixture('PerformanceSpeechParametersV1')
            self.assertFalse(self.validator('PerformanceSpeechParametersV1').is_valid({**speech, field: None}))

    def test_typed_task_shapes_cover_all_nine_customer_capabilities(self):
        cases = [case for case in self.index['cases'] if case['schema'] == '#/$defs/PerformanceRetailTaskV1' and case['valid']]
        self.require_defs()
        values = [json.loads((EXAMPLES / case['file']).read_bytes()) for case in cases]
        self.assertEqual({value['selection']['capability'] for value in values}, {'chat_text','chat_tts','story_image','story_video','ugc_text','ugc_tags','ugc_image','ugc_video','voice_clone'})
        for value in values:
            self.assertTrue(self.validator('PerformanceRetailTaskV1').is_valid(value))
        task = self.fixture('PerformanceRetailTaskV1')
        for capability in ['director_text', 'memory_extract', 'memory_consolidate', 'embedding', 'moderation']:
            changed = copy.deepcopy(task); changed['selection']['capability'] = capability
            self.assertFalse(self.validator('PerformanceRetailTaskV1').is_valid(changed))

    def test_three_quote_goldens_rebuild_exact_original_fingerprints(self):
        for suffix in ['', 'Paid', 'AuthorZero']:
            result = self.fixture('PerformanceRetailQuoteWriteResultV1' + suffix)
            terms = result['quote']['terms']; metadata = result['quote']['metadata']; receipt = result['receipt']
            request = {key: terms[key] for key in ['ownerScopeHash', 'catalogTag', 'preferenceTag', 'task']}
            request['entitlementRevision'] = terms['entitlement']['entitlementRevision']
            expected = H({'kind': 'dreamecho.commerce.' + receipt['operationType'] + '.v1', 'request': request})
            self.assertEqual(receipt['requestFingerprint'], expected)
            self.assertEqual(metadata['contentHash'], H(terms))
            self.assertEqual(receipt['quoteContentHash'], metadata['contentHash'])
            self.assertEqual(receipt['quoteId'], metadata['quoteId'])
            self.assertEqual(receipt['ownerScopeHash'], terms['ownerScopeHash'])
            self.assertEqual(metadata['etag'], '"dreamecho-performance-quote-' + digest({key: metadata[key] for key in ['quoteId','contentHash','issuedAt','expiresAt']}) + '"')
            price = terms['price']
            self.assertEqual(price['priceVersion'], H({'kind':'dreamecho.commerce.performance.retail_price.v1','creditUnit':'dreamecho_credit','displayUnit':'diamond','creditUnitsPerDisplayUnit':'1','selection':terms['task']['selection'],'quantity':1,'retailBaseUnits':price['retailBaseUnits']}))
            quota = terms['quota']
            self.assertEqual(quota['quotaVersion'], H({key:quota[key] for key in ['evaluatedAt','windows','freeBasisVersion']}))
            self.assertEqual(terms['entitlement']['supportHash'], H(terms['entitlement']['supportingPeriods']))
            changed = copy.deepcopy(request); changed['task']['inputHash'] = 'sha256:' + 'f' * 64
            self.assertNotEqual(expected, H({'kind':'dreamecho.commerce.'+receipt['operationType']+'.v1','request':changed}))

    def test_original_operation_and_target_pairs_cannot_be_relabelled(self):
        query = self.fixture('PerformanceRetailQuoteOriginalReadQueryV1')
        self.assertFalse(self.validator('PerformanceRetailQuoteOriginalReadQueryV1').is_valid({**query, 'targetId':'authoring-performance-quotes'}))
        receipt = self.fixture('PerformanceRetailQuoteReceiptV1')
        self.assertFalse(self.validator('PerformanceRetailQuoteReceiptV1').is_valid({**receipt, 'operationType':'authoring_performance_quote.create'}))
        self.assertTrue(self.validator('PerformanceRetailQuoteOriginalReadResultV1').is_valid({'kind':'not_located'}))
        self.assertFalse(self.validator('PerformanceRetailQuoteOriginalReadResultV1').is_valid({'kind':'not_located','canRetry':True}))

    def test_quote_flags_never_claim_reserved_funds_quota_or_execution(self):
        quote = self.fixture('PerformanceRetailQuoteV1')
        for field in ['reservesFunds','reservesQuota','authorizesExecution']:
            self.assertIs(quote[field], False)
            for value in [True, 0, 'false', None]:
                self.assertFalse(self.validator('PerformanceRetailQuoteV1').is_valid({**quote, field:value}))

    def test_identifier_and_timestamp_use_sites_reject_trailing_controls(self):
        for name in ['PerformanceRetailQuoteId','PerformanceVoiceGrantId','PerformanceRetailQuoteTagV1','PerformanceEditorDraftKeyV1']:
            source = self.fixture(name)
            for suffix in ['\n','\r','\x00','\x7f']:
                self.assertFalse(self.validator(name).is_valid(source + suffix), (name, repr(suffix)))
        for name, fields in [('CreatePerformanceRetailQuoteRequest',['ownerScopeHash']),('PerformanceRetailQuoteMetadataV1',['issuedAt','expiresAt','contentHash']),('PerformanceQuoteQuotaWindowV1',['startsAt','endsAt'])]:
            source = self.fixture(name)
            for field in fields:
                self.assertFalse(self.validator(name).is_valid({**source,field:source[field]+'\n'}), (name,field))

    def test_semantic_quota_price_role_and_time_rules_are_not_falsely_schema_claimed(self):
        task = self.fixture('PerformanceRetailTaskV1')
        task['parameters'] = self.fixture('PerformanceImageParametersV1')
        self.assertTrue(self.validator('PerformanceRetailTaskV1').is_valid(task), 'capability/parameter pairing requires semantic validation')
        price = self.fixture('PerformanceRetailPriceV1'); price['chargeUnits'] = '9'
        self.assertTrue(self.validator('PerformanceRetailPriceV1').is_valid(price), 'money/free relationships require semantic validation')
        policy = self.defs['PerformanceRetailQuoteTermsV1']['x-dreamecho-policy']
        self.assertIs(policy['jsonSchemaEnforcesCrossReferences'], False)
        self.assertTrue(policy['closedNoSecrets'])
        normative = self.defs['CreatePerformanceRetailQuoteRequest']['x-dreamecho-policy']
        self.assertEqual(normative['maximumLiveUnexpiredOwnerQuotes'], 64)
        self.assertIs(normative['usesFundingGuard'], False)
        self.assertIs(normative['originalBeforeFreshAdmission'], True)
        self.assertEqual(normative['originalCommandFamily'], 'performance_retail_quote')
        self.assertEqual(normative['budgets']['rawRequestBodyBytes'], 16384)
        self.assertEqual(normative['budgets']['canonicalTaskBytes'], 8192)
        self.assertIs(self.defs['PerformanceRetailQuoteOriginalReadResultV1']['x-dreamecho-policy']['notLocatedAuthorizesRetry'], False)

    def test_five_exact_role_scoped_openapi_31_declarations_and_budgets(self):
        self.require_defs()
        ref = '../json-schema/dreamecho.schema.json#/$defs/'
        for path, method, identity, role, request, response, status in QUOTE_OPERATIONS:
            self.assertIn('/api/dreamecho/v1/' + path, self.api['paths'])
            operation = self.api['paths']['/api/dreamecho/v1/' + path][method]
            self.assertEqual((operation['operationId'], operation['x-dreamecho-required-role']), (identity, role))
            if request: self.assertEqual(operation['requestBody']['content']['application/json']['schema'], {'$ref':ref+request})
            else: self.assertNotIn('requestBody', operation)
            self.assertEqual(operation['responses'][status]['content']['application/json']['schema'], {'$ref':ref+response})
            creating = identity in {'createPerformanceRetailQuote','createAuthoringPerformanceRetailQuote'}
            parameters = {parameter['name']: parameter for parameter in operation['parameters']}
            self.assertEqual('Idempotency-Key' in parameters, creating)
            self.assertNotIn('If-Match', parameters)
            for code in ['400','401','403','409','422','503']:
                self.assertIn(code, operation['responses'])
            if creating: self.assertIn('428', operation['responses'])
            if identity.startswith('readOriginal'): self.assertIs(operation['x-dreamecho-read-only'], True)
            for value in operation['responses'].values():
                self.assertEqual(value['headers']['Cache-Control']['schema']['const'], 'no-store')
            budget = operation['x-dreamecho-performance-quote-budgets']
            self.assertEqual(budget['requestBodyBytes'], 16384 if creating else 4096 if request else 0)
            self.assertEqual(budget['responseBytes'], 65536 if request else 1048576)
            self.assertEqual(budget['onExceeded'], 'reject_whole_request_no_truncation')
        validate_openapi(bundle_openapi(self.api, self.schema))

    def test_exact_five_additive_errors_without_d1_acceptance_surface(self):
        self.require_defs()
        codes = self.defs['ErrorCode']['enum']
        pre_d1_codes = [code for code in stage_document('856', 'schema')['$defs']['ErrorCode']['enum'] if code not in GENERATION_ERROR_CODES]
        self.assertEqual(pre_d1_codes[-5:], QUOTE_ERROR_CODES)
        self.assertEqual(len(codes), len(set(codes)))
        self.assertNotIn('DREAMECHO_PERFORMANCE_QUOTE_EXPIRED', pre_d1_codes)
        self.assertTrue({'PerformanceOwnerOperationId','PerformanceReservationAnchorV1','PerformanceQuoteAcceptanceV1'}.isdisjoint(set(self.defs) - GENERATION_DEFS))
        for code in QUOTE_ERROR_CODES:
            self.assertTrue(self.validator('ErrorCode').is_valid(code))

    def test_generator_renders_quote_types_without_writing_generated_outputs(self):
        self.require_defs()
        ts, py = render_types(self.schema)
        for name in QUOTE_DEFS:
            self.assertIn(name, ts)
            self.assertIn(name, py)

if __name__ == '__main__':
    unittest.main()
