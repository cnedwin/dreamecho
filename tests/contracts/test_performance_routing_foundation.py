"""Private routing metadata contracts; schema/fixtures are not dispatch authority."""
from tests.contracts.historical_stages import stage_document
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
from scripts.dreamecho_generate import render_types
from tests.contracts.performance_routing_inventory import ROUTING_DEFS, ROUTING_BASELINE
from tests.contracts.private_authored_choice_inventory import CHOICE_DEFS, restore_pre_choice_definitions
from tests.contracts.runtime_text_inventory import RUNTIME_TEXT_DEFS, without_runtime_text_definitions
from tests.contracts.author_runtime_inventory import AUTHOR_RUNTIME_DEFS, without_author_runtime_definitions
from tests.contracts.private_scene_transition_inventory import NEW_DEFS as SCENE_DEFS, restore_pre_scene_transition_definitions

ROOT = Path(__file__).resolve().parents[2]


class PerformanceRoutingFoundationContracts(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.schema = json.loads((ROOT / 'contracts/json-schema/dreamecho.schema.json').read_bytes())
        cls.defs = cls.schema['$defs']
        cls.index = json.loads((ROOT / 'contracts/examples/index.json').read_bytes())

    def require_defs(self):
        self.assertTrue(ROUTING_DEFS <= self.defs.keys(), 'missing R22 routing foundation: ' + repr(sorted(ROUTING_DEFS - self.defs.keys())))

    def validator(self, name):
        self.require_defs()
        return Draft202012Validator({'$ref': '#/$defs/' + name, '$defs': self.defs}, format_checker=FormatChecker())

    def fixture(self, name):
        self.require_defs()
        return json.loads((ROOT / 'contracts/examples/accepted' / (name + '.json')).read_bytes())

    def test_exact_private_additions_preserve_all_748_old_definitions_and_public_api(self):
        historical_defs = restore_pre_player_turn_definitions(stage_document('856', 'schema')['$defs'])
        self.require_defs()
        self.assertEqual(len(ROUTING_DEFS), 40)
        old = {name: body for name, body in restore_pre_choice_definitions(without_author_runtime_definitions(without_runtime_text_definitions(restore_pre_scene_transition_definitions(without_generation_adoption_definitions(restore_pre_logical_character_erasure_definitions(historical_defs)))))).items() if name not in ROUTING_DEFS}
        self.assertEqual(len(old), ROUTING_BASELINE['definitionCount'])
        self.assertEqual(hashlib.sha256(rfc8785.dumps(old)).hexdigest(), ROUTING_BASELINE['definitionsHash'])
        self.assertEqual(hashlib.sha256((json.dumps(without_generation_adoption_public_operations(stage_document('856', 'public')), ensure_ascii=False, indent=2) + '\n').encode()).hexdigest(), ROUTING_BASELINE['apiSha256'])

    def test_every_new_field_required_closed_and_no_decode_defaults(self):
        self.require_defs()
        def walk(node):
            if isinstance(node, dict):
                self.assertNotIn('default', node)
                if node.get('type') == 'object':
                    self.assertIs(node.get('additionalProperties'), False)
                    self.assertEqual(set(node['required']), set(node['properties']))
                for key, value in node.items():
                    if not key.startswith('x-'): walk(value)
            elif isinstance(node, list):
                for value in node: walk(value)
        for name in ROUTING_DEFS:
            with self.subTest(definition=name): walk(self.defs[name])

    def test_each_definition_has_valid_fixture_and_indexed_negative_cases(self):
        self.require_defs()
        cases = [case for case in self.index['cases'] if case['schema'].split('/')[-1] in ROUTING_DEFS]
        self.assertEqual({case['schema'].split('/')[-1] for case in cases if case['valid']}, ROUTING_DEFS)
        self.assertGreaterEqual(sum(not case['valid'] for case in cases), 100)
        for case in cases:
            with self.subTest(file=case['file']):
                self.assertEqual(self.validator(case['schema'].split('/')[-1]).is_valid(json.loads((ROOT / 'contracts/examples' / case['file']).read_bytes())), case['valid'])

    def test_health_samples_bind_distinct_actual_calls_not_bare_timestamps(self):
        sample = self.fixture('RoutingFailureSampleV1')
        self.assertEqual(set(sample), {'providerCallId', 'evidenceId', 'firstVerifiedAt', 'eventId', 'circuitGeneration', 'executionEvidenceHash'})
        self.assertFalse(self.validator('RoutingFailureSampleV1').is_valid(sample['firstVerifiedAt']))
        health = self.fixture('RoutingHealthRecordV1')
        self.assertNotIn('recentEligibleFailureTimes', health)
        self.assertFalse(self.validator('RoutingHealthRecordV1').is_valid({**health, 'failureSamples': [sample] * 11}))

    def test_actual_deployment_reference_has_one_revision_and_explicit_capacity(self):
        registry = self.fixture('RoutingProviderDeploymentV1')
        self.assertEqual(set(registry['reference']), {'deploymentId', 'revision', 'configurationHash'})
        self.assertNotIn('sourceVersion', registry)
        for capacity in [0, 1025, None, False, '1']:
            self.assertFalse(self.validator('RoutingProviderDeploymentV1').is_valid({**registry, 'maxInFlight': capacity}))
        for field in ['endpointUrl', 'apiKey', 'password', 'credentialBody']:
            self.assertFalse(self.validator('RoutingProviderDeploymentV1').is_valid({**registry, field: 'secret'}))

    def test_physical_identity_hash_excludes_alias_price_capacity_and_registry_revision(self):
        registry = self.fixture('RoutingProviderDeploymentV1')
        policy = self.defs['RoutingProviderDeploymentV1']['x-dreamecho-policy']
        physical = policy['physicalBindingHashEnvelope']
        def H(value): return 'sha256:' + hashlib.sha256(rfc8785.dumps(value)).hexdigest()
        def binding(value): return {'kind': physical['kind'], **{field: value[field] for field in physical['fields']}}
        self.assertEqual(H(binding(registry)), registry['physicalBindingHash'])
        for mutate in [lambda r: r.update(maxInFlight=1024), lambda r: r['reference'].update(revision=2), lambda r: r.update(active=False, authorizationVersion=2), lambda r: r.update(workerId='de_worker_'+'1'*26, writerId='de_writer_'+'1'*26)]:
            changed = copy.deepcopy(registry); mutate(changed)
            self.assertEqual(H(binding(changed)), registry['physicalBindingHash'])
        for field in ['providerProfileVersion', 'runtimeDeploymentRevision', 'runtimeAuthenticationKeyVersion', 'credentialReferenceGeneration', 'runtimeProtocolVersion']:
            changed = copy.deepcopy(registry); changed[field] += 1
            self.assertNotEqual(H(binding(changed)), registry['physicalBindingHash'], field)
        for field in ['displayLabel', 'retailPrice', 'sourceVersion', 'runtimeLogin']:
            self.assertNotIn(field, registry)
            self.assertFalse(self.validator('RoutingProviderDeploymentV1').is_valid({**registry, field: 'must reject'}))
        self.assertIn('NEVER increment', policy['physicalVersionCounterMeaning'])

    def test_registry_revision_capacity_and_real_physical_change_goldens_have_exact_hashes(self):
        original = self.fixture('RoutingProviderDeploymentV1')
        same = self.fixture('RoutingProviderDeploymentV1CapacityRevision')
        self.assertEqual(same['reference']['deploymentId'], original['reference']['deploymentId'])
        self.assertEqual(same['physicalBindingHash'], original['physicalBindingHash'])
        self.assertNotEqual(same['reference']['configurationHash'], original['reference']['configurationHash'])
        physical = self.defs['RoutingProviderDeploymentV1']['x-dreamecho-policy']['physicalBindingHashEnvelope']
        for suffix in ['EndpointChanged', 'CredentialChanged', 'RuntimeProtocolChanged']:
            changed = self.fixture('RoutingProviderDeploymentV1'+suffix)
            self.assertNotEqual(changed['reference']['deploymentId'], original['reference']['deploymentId'])
            self.assertEqual(changed['reference']['revision'], 1)
            expected = 'sha256:' + hashlib.sha256(rfc8785.dumps({'kind': physical['kind'], **{field: changed[field] for field in physical['fields']}})).hexdigest()
            self.assertEqual(changed['physicalBindingHash'], expected)
            self.assertNotEqual(changed['physicalBindingHash'], original['physicalBindingHash'])

    def test_three_candidate_locks_two_attempts_and_original_budget_hard_bounds(self):
        locks = self.fixture('RoutingHealthLockSetV1')
        self.assertFalse(self.validator('RoutingHealthLockSetV1').is_valid([]))
        self.assertFalse(self.validator('RoutingHealthLockSetV1').is_valid([locks[0]] * 4))
        selection = self.fixture('RoutingFrozenSelectionV1')
        self.assertFalse(self.validator('RoutingFrozenSelectionV1').is_valid({**selection, 'orderedModels': [selection['orderedModels'][0]] * 4}))
        binding = self.fixture('RoutingAttemptBindingV1')
        self.assertFalse(self.validator('RoutingAttemptBindingV1').is_valid({**binding, 'attemptNumber': 3}))
        budget = self.fixture('RoutingBudgetSnapshotV1')
        for field, value in [('normalLimit', 5), ('extraLimit', 2), ('normalUsed', 5), ('extraUsed', 2)]:
            self.assertFalse(self.validator('RoutingBudgetSnapshotV1').is_valid({**budget, field: value}))

    def test_not_executed_partial_unknown_and_cost_unknown_stay_distinct(self):
        evidence = self.fixture('RoutingExecutionEvidenceV1')
        self.assertEqual(evidence['kind'], 'not_sent')
        self.assertFalse(self.validator('RoutingExecutionEvidenceV1').is_valid({**evidence, 'outputState': 'partial'}))
        self.assertFalse(self.validator('RoutingExecutionEvidenceV1').is_valid({**evidence, 'kind': 'FAILED'}))
        cost = self.fixture('RoutingProviderCostObservationV1')
        self.assertEqual(cost['state'], 'unknown')
        self.assertFalse(self.validator('RoutingProviderCostObservationV1').is_valid({**cost, 'actualUnits': '0'}))

    def test_commit_unknown_is_bodyless_without_transferable_capability(self):
        query = self.fixture('RoutingAttemptOriginalQueryV1')
        unknown = {'knowledge': 'unknown', 'kind': 'reconciling', 'originalQuery': query, 'code': 'DREAMECHO_OPERATION_UNKNOWN_OUTCOME'}
        valid = self.validator('RoutingAdmissionResultV1')
        self.assertTrue(valid.is_valid(unknown))
        for field in ['original', 'permit', 'sendAuthorization', 'result', 'providerOptions']:
            self.assertFalse(valid.is_valid({**unknown, field: {}}))
        self.assertTrue(self.validator('RoutingAttemptOriginalResultV1').is_valid({'kind': 'not_located'}))
        self.assertFalse(self.validator('RoutingAttemptOriginalResultV1').is_valid({'kind': 'not_located', 'safeToReplay': True}))

    def test_private_scope_is_author_operation_without_fake_world_identity(self):
        anchor = self.fixture('RoutingOperationAnchorV1')
        self.assertEqual(anchor['kind'], 'author_performance_operation')
        for field in ['turnId', 'runId', 'instanceId', 'branchId', 'sessionEpoch']:
            self.assertFalse(self.validator('RoutingOperationAnchorV1').is_valid({**anchor, field: 'fake'}))
        self.assertEqual(self.fixture('RoutingFrozenSelectionV1')['modeKey'], None)

    def test_generator_accepts_exact_new_shapes_without_source_generated_writes(self):
        self.require_defs()
        ts, py = render_types(self.schema)
        for name in ROUTING_DEFS:
            self.assertIn('export type ' + name + ' =', ts)
            self.assertIn(name, py)

    def test_original_evidence_and_incident_goldens_reconstruct_exact_hashes(self):
        H = lambda value: 'sha256:' + hashlib.sha256(rfc8785.dumps(value)).hexdigest()
        request = self.fixture('RoutingAdmissionRequestV1')
        fingerprint = H({'kind': 'dreamecho.operations.routing_attempt.admit.v1', 'request': {k: v for k, v in request.items() if k != 'commandIdempotencyKey'}})
        attempt = self.fixture('RoutingAttemptV1')
        self.assertEqual(attempt['body']['binding']['requestFingerprint'], fingerprint)
        self.assertEqual(attempt['body']['binding']['frozenSelectionHash'], H(request['frozenSelection']))
        self.assertEqual(attempt['contentHash'], H({'kind': 'dreamecho.operations.routing_attempt.original.v1', 'body': attempt['body']}))
        receipt = self.fixture('RoutingExecutionEvidenceReceiptV1')
        self.assertEqual(receipt['body']['attemptContentHash'], attempt['contentHash'])
        self.assertEqual(receipt['contentHash'], H({'kind': 'dreamecho.operations.routing_execution_evidence.v1', 'body': receipt['body']}))
        incident = self.fixture('RoutingOpenIncidentV1')
        self.assertEqual(incident['triggerEvidenceHash'], H({'kind': 'dreamecho.operations.routing_incident_trigger.v1', 'sourceGeneration': incident['sourceGeneration'], 'triggeringRouteHash': incident['triggeringRouteHash'], 'triggerSamples': incident['triggerSamples']}))
        self.assertEqual(len({v['providerCallId'] for v in incident['triggerSamples']}), 2)
        self.assertEqual(len({v['firstVerifiedAt'] for v in incident['triggerSamples']}), 1, 'equal DB timestamps are valid for distinct calls')
        opened = self.fixture('RoutingHealthRecordV1Open')
        self.assertGreater(opened['circuitGeneration'], incident['sourceGeneration'])
        self.assertEqual(opened['failureSamples'], [])

    def test_canonical_contains_published_hash_and_recovery_semantics_without_work_dependency(self):
        self.require_defs()
        for name, key in [('RoutingProviderDeploymentV1', 'physicalBindingHashEnvelope'), ('RoutingProviderDeploymentV1', 'configurationHashEnvelope'), ('RoutingAdmissionRequestV1', 'requestFingerprint'), ('RoutingAttemptV1', 'contentHash'), ('RoutingExecutionEvidenceBodyV1', 'receiptContentHash'), ('RoutingHealthEventV1', 'contentHash'), ('RoutingOpenIncidentV1', 'triggerEvidenceHash')]:
            self.assertIn(key, self.defs[name]['x-dreamecho-policy'])
        sample = self.defs['RoutingFailureSampleV1']['x-dreamecho-policy']
        self.assertEqual(sample['maximumSamples'], 10)
        self.assertIn('narrower', sample['retention'])
        self.assertIn('unknown', sample['excluded'][0].lower())

    def test_hash_envelope_fields_are_literal_json_keys_with_closed_source_pointers(self):
        policy = self.defs['RoutingProviderDeploymentV1']['x-dreamecho-policy']
        for name in ['physicalBindingHashEnvelope', 'configurationHashEnvelope']:
            envelope = policy[name]
            self.assertEqual(set(envelope['fields']), set(envelope['fieldSources']))
            self.assertIs(envelope['fieldSourcesClosed'], True)
            self.assertTrue(all(' ' not in field for field in envelope['fields']))
            self.assertEqual(envelope['literalFields'], {'kind': envelope['kind']})
            self.assertEqual(envelope['algorithm']['canonicalization'], 'RFC8785')
            self.assertEqual(envelope['algorithm']['encoding'], 'UTF-8')
            self.assertEqual(envelope['algorithm']['digest'], 'SHA-256')
            self.assertEqual(envelope['algorithm']['hexEncoding'], 'lowercase hexadecimal')
            self.assertEqual(envelope['algorithm']['resultPrefix'], 'sha256:')
        config = policy['configurationHashEnvelope']
        self.assertEqual(config['fieldSources']['deploymentId'], '/reference/deploymentId')
        self.assertEqual(config['fieldSources']['revision'], '/reference/revision')


if __name__ == '__main__': unittest.main()
