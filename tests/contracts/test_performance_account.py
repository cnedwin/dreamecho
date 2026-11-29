"""S2B structural wire contracts; semantic authority remains Core domain/application."""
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
from tests.contracts.performance_account_inventory import ACCOUNT_DEFS, ACCOUNT_ERROR_CODES, ACCOUNT_OPERATIONS
from tests.contracts.performance_quote_inventory import QUOTE_DEFS, QUOTE_ERROR_CODES, QUOTE_OPERATIONS
from tests.contracts.performance_routing_inventory import ROUTING_DEFS
from tests.contracts.private_authored_choice_inventory import CHOICE_DEFS, restore_pre_choice_definitions
from tests.contracts.runtime_text_inventory import RUNTIME_TEXT_DEFS, without_runtime_text_definitions
from tests.contracts.author_runtime_inventory import AUTHOR_RUNTIME_DEFS, without_author_runtime_definitions
from tests.contracts.private_scene_transition_inventory import NEW_DEFS as SCENE_DEFS, restore_pre_scene_transition_definitions
from tests.contracts.private_public_consequence_inventory import NEW_DEFS as CONSEQUENCE_DEFS

ROOT = Path(__file__).resolve().parents[2]
EXAMPLES = ROOT / 'contracts/examples'
CUSTOMER_CAPABILITIES = ['chat_text', 'chat_tts', 'story_image', 'story_video', 'ugc_text', 'ugc_tags', 'ugc_image', 'ugc_video', 'voice_clone']
MODES = ['quick_chat', 'deep_story', 'soul_mate']
SLOTS = [(capability, mode) for mode in MODES for capability in ['chat_text', 'chat_tts']] + [(capability, None) for capability in CUSTOMER_CAPABILITIES[2:]]

def digest(value):
    return hashlib.sha256(rfc8785.dumps(value)).hexdigest()

def fixture(name):
    return json.loads((EXAMPLES / 'accepted' / (name + '.json')).read_bytes())

class PerformanceAccountContracts(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.schema = json.loads((ROOT / 'contracts/json-schema/dreamecho.schema.json').read_bytes())
        cls.defs = cls.schema['$defs']
        cls.api = json.loads((ROOT / 'contracts/openapi/public.openapi.json').read_bytes())
        cls.index = json.loads((EXAMPLES / 'index.json').read_bytes())

    def validator(self, name):
        self.assertTrue(name in self.defs, 'missing canonical account definition: ' + name)
        return Draft202012Validator({'$ref': '#/$defs/' + name, '$defs': self.defs}, format_checker=FormatChecker())

    def test_pre_s2b_622_definitions_616_examples_and_53_operations_are_unchanged(self):
        historical_defs = restore_pre_player_turn_definitions(stage_document('856', 'schema')['$defs'])
        self.assertEqual(len(ACCOUNT_DEFS), 40)
        old = copy.deepcopy({name: body for name, body in restore_pre_choice_definitions(without_author_runtime_definitions(without_runtime_text_definitions(restore_pre_scene_transition_definitions(without_generation_adoption_definitions(restore_pre_logical_character_erasure_definitions(historical_defs)))))).items() if name not in ACCOUNT_DEFS | QUOTE_DEFS | GENERATION_DEFS | ROUTING_DEFS})
        old['ErrorCode']['enum'] = [code for code in old['ErrorCode']['enum'] if code not in ACCOUNT_ERROR_CODES + QUOTE_ERROR_CODES + GENERATION_ERROR_CODES]
        self.assertEqual(len(old), 622)
        self.assertEqual(digest(old), '0e291eaf4b5a9028c461727bcc51ef1af15ecb94eeb52e9839b5947884092be3')
        cases = [case for case in restore_pre_execution_closure_examples(stage_document('856', 'examples')['cases']) if case['schema'].split('/')[-1] not in ACCOUNT_DEFS | QUOTE_DEFS | GENERATION_DEFS | ROUTING_DEFS | CHOICE_DEFS | CONSEQUENCE_DEFS | RUNTIME_TEXT_DEFS | AUTHOR_RUNTIME_DEFS | SCENE_DEFS | GENERATION_ADOPTION_DEFS]
        self.assertEqual(len(cases), 616)
        old_index = {**stage_document('856', 'examples'), 'cases': cases}
        self.assertEqual(digest(old_index), 'fbd08a3dd758b8933e014ab1cca07b00b46821c37d4d843e645f69170ff6c8ca')
        raw_files = {case['file']: hashlib.sha256((EXAMPLES / case['file']).read_bytes()).hexdigest() for case in cases}
        self.assertEqual(digest(raw_files), '3bef3830c9276fc175d0cbe91daabd9e9cc9ee2cdc032ec5c97e6689c4e8623b')
        old_api = without_generation_adoption_public_operations(stage_document('856', 'public'))
        for path, *_ in ACCOUNT_OPERATIONS: old_api['paths'].pop('/api/dreamecho/v1/' + path, None)
        for path, *_ in QUOTE_OPERATIONS: old_api['paths'].pop('/api/dreamecho/v1/' + path, None)
        for path, *_ in GENERATION_OPERATIONS: old_api['paths'].pop('/api/dreamecho/v1/' + path, None)
        self.assertEqual(digest(old_api), '2dbfca5be01696c471e51a2d73adf682af55e3b4cc895c42e735178a3428dec0')

    def test_exact_new_inventory_and_all_indexed_account_examples(self):
        self.assertTrue(ACCOUNT_DEFS <= self.defs.keys(), sorted(ACCOUNT_DEFS - self.defs.keys()))
        cases = [case for case in self.index['cases'] if case['schema'].split('/')[-1] in ACCOUNT_DEFS]
        self.assertEqual({case['schema'].split('/')[-1] for case in cases if case['valid']}, ACCOUNT_DEFS)
        self.assertGreaterEqual(sum(not case['valid'] for case in cases), 60)
        for case in cases:
            with self.subTest(file=case['file']):
                value = json.loads((EXAMPLES / case['file']).read_bytes())
                errors = list(self.validator(case['schema'].split('/')[-1]).iter_errors(value))
                self.assertEqual(not errors, case['valid'], '\n'.join(error.message for error in errors))

    def test_all_new_objects_closed_required_no_defaults_and_typed_string_constants(self):
        self.assertTrue(ACCOUNT_DEFS <= self.defs.keys())
        def visit(node):
            if isinstance(node, dict):
                self.assertNotIn('default', node)
                if isinstance(node.get('const'), str): self.assertEqual(node.get('type'), 'string')
                if node.get('type') == 'object':
                    self.assertIs(node.get('additionalProperties'), False)
                    self.assertEqual(set(node['required']), set(node['properties']))
                for key, value in node.items():
                    if not key.startswith('x-'): visit(value)
            elif isinstance(node, list):
                for value in node: visit(value)
        for name in ACCOUNT_DEFS: visit(self.defs[name])
        for name in ACCOUNT_DEFS:
            source = fixture(name)
            valid = self.validator(name)
            if not isinstance(source, dict): continue
            for key in source:
                body = copy.deepcopy(source); del body[key]
                with self.subTest(schema=name, missing=key): self.assertFalse(valid.is_valid(body))
            self.assertFalse(valid.is_valid({**source, 'untrustedExtension': {'provider': 'secret'}}), name)

    def test_customer_capabilities_origins_and_availability_are_exact(self):
        self.assertEqual(self.defs.get('CustomerPerformanceCapabilityKeyV1', {}).get('enum'), CUSTOMER_CAPABILITIES)
        self.assertEqual(self.defs.get('EntitlementGrantOriginV1', {}).get('enum'), ['operations_grant', 'development_fixture'])
        availability = fixture('CustomerPerformanceStageAvailabilityV1')
        for field in availability:
            for value in ['configured', 'available', True, 1, None]:
                self.assertFalse(self.validator('CustomerPerformanceStageAvailabilityV1').is_valid({**availability, field: value}))
        for capability in ['director_text', 'memory_extract', 'memory_consolidate', 'embedding', 'moderation']:
            self.assertFalse(self.validator('CustomerPerformanceCapabilityKeyV1').is_valid(capability))
        grant = fixture('GrantAccountEntitlementRequest')
        self.assertFalse(self.validator('GrantAccountEntitlementRequest').is_valid({**grant, 'origin': 'verified_payment'}))

    def test_safe_counters_money_strings_and_single_line_scope_guards(self):
        metadata = fixture('PerformancePreferenceMetadataV1')
        valid = self.validator('PerformancePreferenceMetadataV1')
        for revision, updated in [(0, None), (1, '2026-10-31T00:00:00Z'), (9007199254740991, '2026-10-31T00:00:00Z')]:
            self.assertTrue(valid.is_valid({**metadata, 'revision': revision, 'updatedAt': updated}))
        for revision, updated in [(0, '2026-10-31T00:00:00Z'), (1, None), (-1, None), (9007199254740992, '2026-10-31T00:00:00Z'), (False, None), ('0', None)]:
            self.assertFalse(valid.is_valid({**metadata, 'revision': revision, 'updatedAt': updated}))
        offer = fixture('CustomerPerformanceOfferV1')
        for value in ['0', '9007199254740993', '999999999999999999']:
            self.assertTrue(self.validator('CustomerPerformanceOfferV1').is_valid({**offer, 'fixedDiamondUnits': value}))
        for value in ['00', '1\n', '0\r', '1e2', '1.0', '1000000000000000000', 0, False, None]:
            self.assertFalse(self.validator('CustomerPerformanceOfferV1').is_valid({**offer, 'fixedDiamondUnits': value}), repr(value))
        subscription = fixture('CustomerPerformanceSubscriptionV1')
        subscription['price']['minorUnits'] = '1\n'
        self.assertFalse(self.validator('CustomerPerformanceSubscriptionV1').is_valid(subscription))
        for name, fields in [('PerformancePreferenceMetadataV1', ['principalId','contentHash','ownerScopeHash']), ('GrantAccountEntitlementRequest', ['targetPrincipalId','validFrom','validUntil','issuerScopeHash']), ('PerformanceAccountIssuerContextV1', ['issuerScopeHash'])]:
            source = fixture(name)
            for field in fields:
                self.assertFalse(self.validator(name).is_valid({**source, field: source[field] + '\n'}), (name, field))

    def test_thirteen_independent_slots_and_nullable_fields_remain_literal(self):
        definition = fixture('PerformancePreferenceDefinitionV1')
        self.assertEqual([(row['capability'], row['modeKey']) for row in definition['offerSelections']], SLOTS)
        self.assertEqual(len({row['offerKey'] for row in definition['offerSelections']}), 13)
        self.assertTrue(self.validator('PerformancePreferenceDefinitionV1').is_valid(definition))
        row = fixture('PerformancePreferredOfferV1')
        self.assertFalse(self.validator('PerformancePreferredOfferV1').is_valid({**row, 'modeKey': None}))
        row = {'capability': 'ugc_tags', 'modeKey': None, 'offerKey': 'tags_independent'}
        self.assertTrue(self.validator('PerformancePreferredOfferV1').is_valid(row))
        self.assertFalse(self.validator('PerformancePreferredOfferV1').is_valid({**row, 'modeKey': 'quick_chat'}))
        self.assertTrue(self.validator('PerformancePreferenceDefinitionV1').is_valid({'schemaVersion':'1','selectedModeKey':None,'offerSelections':[]}))
        self.assertFalse(self.validator('PerformancePreferenceDefinitionV1').is_valid({**definition,'offerSelections':definition['offerSelections'] + [definition['offerSelections'][0]]}))
        period = fixture('CurrentAccountEntitlementPeriodV1FixtureUnavailable')
        self.assertEqual((period['origin'], period['state'], period['benefitsAvailable']), ('development_fixture','active',False))
        self.assertTrue(self.validator('CurrentAccountEntitlementPeriodV1').is_valid(period))

    def test_relational_rules_are_owned_by_semantic_validation_not_schema_claims(self):
        definition = fixture('PerformancePreferenceDefinitionV1')
        duplicate = {**definition, 'offerSelections': [definition['offerSelections'][0]] * 2}
        self.assertTrue(self.validator('PerformancePreferenceDefinitionV1').is_valid(duplicate))
        self.assertTrue(self.validator('PerformancePreferenceDefinitionV1').is_valid({**definition,'offerSelections':list(reversed(definition['offerSelections']))}))
        policy = self.defs['PerformancePreferenceDefinitionV1']['x-dreamecho-policy']
        self.assertIs(policy['jsonSchemaEnforcesCrossReferences'], False)
        self.assertIs(policy['jsonSchemaEnforcesSlotOrderOrUniqueness'], False)
        self.assertEqual(policy['slotOrder'], [[capability, mode] for capability, mode in SLOTS])
        self.assertFalse(self.defs['PerformancePreferenceOriginalReadResultV1']['x-dreamecho-policy']['notLocatedAuthorizesRetry'])
        self.assertFalse(self.defs['AccountEntitlementOriginalReadResultV1']['x-dreamecho-policy']['notLocatedAuthorizesRetry'])

    def test_scoped_hashes_etags_fingerprints_and_immutable_event_goldens(self):
        result = fixture('PerformancePreferenceWriteResultV1')
        metadata = result['snapshot']['metadata']
        self.assertEqual(metadata['contentHash'], 'sha256:' + digest(result['snapshot']['definition']))
        tag_input = {key: metadata[key] for key in ['contentHash','ownerScopeHash','principalId','revision']}
        self.assertEqual(metadata['etag'], '"dreamecho-performance-preferences-' + digest(tag_input) + '"')
        request = fixture('ReplacePerformancePreferencesRequest')
        fp_input = {'ifMatch': result['receipt']['previousMetadata']['etag'], 'kind':'dreamecho.commerce.performance_preferences.replace.v1', 'request':request}
        self.assertEqual(result['receipt']['requestFingerprint'], 'sha256:' + digest(fp_input))
        self.assertEqual(result['receipt']['ownerScopeHash'], request['ownerScopeHash'])
        for suffix, kind in [('', 'grant'), ('Revocation', 'revoke')]:
            result = fixture('AccountEntitlementWriteResultV1' + suffix)
            event = result['event']; receipt = result['receipt']; metadata = receipt['metadata']
            self.assertEqual(event['kind'], kind)
            self.assertEqual(metadata['eventHash'], 'sha256:' + digest(event))
            self.assertEqual(metadata['etag'], '"dreamecho-entitlement-event-' + digest({key:metadata[key] for key in ['entitlementRevision','eventHash','operationId']}) + '"')
            self.assertEqual(event['issuerScopeHash'], receipt['issuerScopeHash'])
            self.assertEqual(event['ownerScopeHash'], receipt['ownerScopeHash'])
            if kind == 'grant': self.assertEqual(event['benefitsHash'], 'sha256:' + digest(event['benefits']))
        state = fixture('CustomerPerformanceAccountStateV1')
        self.assertEqual(state['contentHash'], 'sha256:' + digest(state['body']))
        catalog = state['body']['catalog']
        self.assertEqual(catalog['contentHash'], 'sha256:' + digest(catalog['definition']))
        self.assertEqual(catalog['etag'], '"dreamecho-capability-catalog-' + digest(catalog['definition']) + '"')
        principal = fixture('PerformancePreferenceMetadataV1')['principalId']
        triples = [{'tenantId':'de_tenant_' + tenant * 26, 'principalId':principal, 'region':region} for tenant,region in [('a','region-a'),('b','region-a'),('a','region-b')]]
        scopes = ['sha256:' + digest(triple) for triple in triples]
        self.assertEqual(len(set(scopes)), 3)
        self.assertEqual(scopes[0], 'sha256:c6c00cbcd2cdb8b89d36982be191f250beaea0d0d6ef8f22209b9b9926db1c44')
        tags = [digest({**tag_input, 'ownerScopeHash':scope}) for scope in scopes]
        self.assertEqual(len(set(tags)),3)
        fingerprints = [digest({**fp_input,'request':{**request,'ownerScopeHash':scope}}) for scope in scopes]
        self.assertEqual(len(set(fingerprints)),3)

    def test_issuer_scope_and_exact_original_inputs_bind_both_entitlement_fingerprints(self):
        policy_tag = fixture('PerformancePolicyMetadataV1')['etag']
        grant = fixture('GrantAccountEntitlementRequest')
        revoke = fixture('RevokeAccountEntitlementRequest')
        grant_result = fixture('AccountEntitlementWriteResultV1')
        revoke_result = fixture('AccountEntitlementWriteResultV1Revocation')
        grant_input = {'ifMatch':policy_tag,'kind':'dreamecho.commerce.entitlement.grant.v1','request':grant}
        revoke_input = {'kind':'dreamecho.commerce.entitlement.revoke.v1','periodId':revoke_result['event']['periodId'],'request':revoke}
        self.assertEqual(grant_result['receipt']['requestFingerprint'],'sha256:' + digest(grant_input))
        self.assertEqual(revoke_result['receipt']['requestFingerprint'],'sha256:' + digest(revoke_input))
        for original in [grant_input,revoke_input]:
            changed = copy.deepcopy(original)
            changed['request']['issuerScopeHash'] = 'sha256:' + 'f' * 64
            self.assertNotEqual(digest(original),digest(changed))
        self.assertNotEqual(digest(grant_input),digest({**grant_input,'ifMatch':fixture('CustomerPerformanceCatalogV1')['etag']}))
        self.assertNotEqual(digest(revoke_input),digest({**revoke_input,'periodId':'de_entitlement_period_' + '9' * 26}))
        for result in [grant_result,revoke_result]:
            receipt = result['receipt']; event = result['event']
            self.assertNotEqual(receipt['issuerPrincipalId'],receipt['targetPrincipalId'])
            for field,principal in [('issuerScopeHash',receipt['issuerPrincipalId']),('ownerScopeHash',receipt['targetPrincipalId'])]:
                self.assertEqual(receipt[field],'sha256:' + digest({'tenantId':'de_tenant_' + 'a' * 26,'principalId':principal,'region':'region-a'}))
                self.assertEqual(event[field],receipt[field])

    def test_collection_caps_are_inclusive_and_public_projections_exclude_private_fields(self):
        catalog = fixture('CustomerPerformanceCatalogDefinitionV1')
        for field,limit in [('offers',128),('subscriptions',32)]:
            self.assertTrue(self.validator('CustomerPerformanceCatalogDefinitionV1').is_valid({**catalog,field:[catalog[field][0]] * limit}))
            self.assertFalse(self.validator('CustomerPerformanceCatalogDefinitionV1').is_valid({**catalog,field:[catalog[field][0]] * (limit+1)}))
        state = fixture('CustomerPerformanceAccountStateBodyV1')
        self.assertTrue(self.validator('CustomerPerformanceAccountStateBodyV1').is_valid({**state,'periods':state['periods'] * 128}))
        benefits = fixture('AccountEntitlementBenefitsV1')
        self.assertTrue(self.validator('AccountEntitlementBenefitsV1').is_valid({**benefits,'quotaPolicies':benefits['quotaPolicies'] * 32}))
        public_fields = set()
        visited = set()
        def collect(node):
            if isinstance(node,dict):
                if '$ref' in node:
                    name = node['$ref'].split('/')[-1]
                    if name not in visited:
                        visited.add(name); collect(self.defs[name])
                public_fields.update(node.get('properties',{}))
                for key,value in node.items():
                    if not key.startswith('x-'): collect(value)
            elif isinstance(node,list):
                for value in node: collect(value)
        collect(self.defs['CustomerPerformanceCatalogV1'])
        collect(self.defs['CustomerPerformanceAccountStateV1'])
        self.assertFalse(public_fields & {'provider','providerKey','providerModelKey','models','routes','routeKey','backupModelKey','providerCostUpperBound','policyId','publishedBy','issuerPrincipalId','issuerScopeHash','benefitsHash','paymentReference','revocationReason'})
        self.assertEqual(set(fixture('CustomerPerformanceSubscriptionV1')),{'key','label','grantedModeKeys','price'})

    def test_eight_role_scoped_declarations_and_precise_request_budgets(self):
        ref = '../json-schema/dreamecho.schema.json#/$defs/'
        for path, method, identity, role, request, response, success in ACCOUNT_OPERATIONS:
            with self.subTest(operation=identity):
                self.assertTrue('/api/dreamecho/v1/' + path in self.api['paths'], path)
                operation = self.api['paths']['/api/dreamecho/v1/' + path][method]
                self.assertEqual((operation['operationId'],operation['x-dreamecho-required-role']), (identity,role))
                self.assertEqual(operation['responses'][success]['content']['application/json']['schema'], {'$ref':ref + response})
                if request: self.assertEqual(operation['requestBody']['content']['application/json']['schema'], {'$ref':ref + request})
                else: self.assertNotIn('requestBody', operation)
                params = {parameter['name']:parameter for parameter in operation['parameters']}
                writing = identity in {'replacePerformancePreferences','grantAccountEntitlement','revokeAccountEntitlement'}
                self.assertEqual('Idempotency-Key' in params, writing)
                self.assertEqual('If-Match' in params, identity in {'replacePerformancePreferences','grantAccountEntitlement'})
                if writing: self.assertIn('428',operation['responses'])
                if identity.startswith('readOriginal'): self.assertIs(operation['x-dreamecho-read-only'],True)
                for status in ['400','401','403','409','422','503']: self.assertIn(status,operation['responses'])
                for value in operation['responses'].values(): self.assertEqual(value['headers']['Cache-Control']['schema']['const'],'no-store')
                budgets = operation['x-dreamecho-performance-account-budgets']
                self.assertEqual(budgets['requestBodyBytes'], 16384 if identity == 'replacePerformancePreferences' else 4096 if request else 0)
                self.assertEqual(budgets['responseBytes'], 65536 if identity.startswith('readOriginal') else 1048576)
                self.assertEqual(budgets['onExceeded'],'reject_whole_request_no_truncation')
        state = self.api['paths']['/api/dreamecho/v1/performance-account']['get']
        self.assertNotIn('ETag', state['responses']['200']['headers'])
        validate_openapi(bundle_openapi(self.api, self.schema))

    def test_nine_error_codes_are_additive_unique_and_closed(self):
        codes = self.defs['ErrorCode']['enum']
        # D0 adds exactly its named inventory; retain the pre-D0 S2B tail proof.
        pre_quote_codes = [code for code in stage_document('856', 'schema')['$defs']['ErrorCode']['enum'] if code not in QUOTE_ERROR_CODES + GENERATION_ERROR_CODES]
        self.assertEqual(pre_quote_codes[-9:], ACCOUNT_ERROR_CODES)
        self.assertEqual(len(codes),len(set(codes)))
        for code in ACCOUNT_ERROR_CODES: self.assertTrue(self.validator('ErrorCode').is_valid(code))

    def test_generator_renders_all_forty_without_output_mutation(self):
        self.assertTrue(ACCOUNT_DEFS <= self.defs.keys())
        ts, py = render_types(self.schema)
        for name in ACCOUNT_DEFS:
            self.assertIn(name,ts)
            self.assertIn(name,py)

if __name__ == '__main__':
    unittest.main()
