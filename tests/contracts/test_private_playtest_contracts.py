"""Private playtest wire checks, not live authorization/runtime acceptance."""
import base64
import copy
import hashlib
import json
from pathlib import Path
import unittest

from tests.contracts.historical_stages import stage_document

import rfc8785
from jsonschema import Draft202012Validator, FormatChecker

ROOT = Path(__file__).resolve().parents[2]
POLICY = ROOT / 'contracts/examples/policies/PrivatePlaytestContractGoldenCorpus.json'


def digest(value):
    return 'sha256:' + hashlib.sha256(rfc8785.dumps(value)).hexdigest()


class PrivatePlaytestContracts(unittest.TestCase):
    def setUp(self):
        self.schema = json.loads((ROOT / 'contracts/json-schema/dreamecho.schema.json').read_bytes())
        self.api = json.loads((ROOT / 'contracts/openapi/public.openapi.json').read_bytes())

    def validator(self, name):
        self.assertIn(name, self.schema['$defs'], 'private playtest definition is missing')
        return Draft202012Validator({'$ref': '#/$defs/' + name, '$defs': self.schema['$defs']}, format_checker=FormatChecker())

    def corpus(self):
        self.assertTrue(POLICY.is_file(), 'private playtest golden corpus is missing')
        return json.loads(POLICY.read_bytes())

    def test_seven_explicit_role_operations_and_metadata_original_recovery(self):
        expected = {
            'createPrivatePlaytestGrant': ('AUTHOR', 201, 'CreatePrivatePlaytestGrantRequest', 'PrivatePlaytestGrantWrite'),
            'revokePrivatePlaytestGrant': ('AUTHOR', 200, 'RevokePrivatePlaytestGrantRequest', 'PrivatePlaytestGrantWrite'),
            'readPrivatePlaytestGrantOriginal': ('AUTHOR', 200, 'PrivatePlaytestGrantOriginalReadQuery', 'PrivatePlaytestGrantOriginalReadResult'),
            'getPrivatePlaytest': ('PLAYER', 200, None, 'PrivatePlaytestDescriptor'),
            'createPrivatePlaytestWorld': ('PLAYER', 201, 'CreatePrivatePlaytestWorldRequest', 'PrivatePlaytestWorldLocated'),
            'readPrivatePlaytestWorldOriginal': ('PLAYER', 200, 'PrivatePlaytestWorldOriginalReadQuery', 'PrivatePlaytestWorldOriginalReadResult'),
            'getWorldEntryView': ('PLAYER', 200, None, 'WorldEntryView'),
        }
        operations = {op['operationId']: op for item in self.api['paths'].values() for op in item.values() if isinstance(op, dict) and 'operationId' in op}
        self.assertTrue(set(expected) <= operations.keys(), 'private playtest operations are missing')
        for name, (role, status, request, response) in expected.items():
            with self.subTest(operation=name):
                op = operations[name]
                self.assertEqual(op['x-dreamecho-required-role'], role)
                result = op['responses'][str(status)]
                self.assertEqual(result['content']['application/json']['schema']['$ref'], '../json-schema/dreamecho.schema.json#/$defs/' + response)
                self.assertEqual(result['headers']['Cache-Control']['schema']['const'], 'no-store')
                if request:
                    self.assertEqual(op['requestBody']['content']['application/json']['schema']['$ref'], '../json-schema/dreamecho.schema.json#/$defs/' + request)
                if name.startswith(('read', 'get')):
                    self.assertTrue(op['x-dreamecho-read-only'])
                    self.assertTrue(op['x-dreamecho-nonmutating'])
                    self.assertNotIn('x-dreamecho-idempotency', op)
                else:
                    self.assertIn('x-dreamecho-idempotency', op)
                self.assertNotIn('410', op['responses'], 'bodyless original receipt needs no erased-body substitute')
                self.assertIn('503', op['responses'])

    def test_new_public_openapi_bundle_is_officially_valid(self):
        from scripts.dreamecho_generate import bundle_openapi
        from openapi_spec_validator import validate
        validate(bundle_openapi(self.api, self.schema))

    def test_exact_cue_array_and_real_nonempty_ingress_shape(self):
        requirements = self.schema['$defs'].get('PrivatePlaytestCompatibilityRequirements')
        self.assertIsNotNone(requirements, 'private playtest compatibility is missing')
        self.assertEqual(requirements['properties']['requiredCueKinds']['const'], ['scene', 'dialogue', 'expression', 'gesture'])
        manifest = self.schema['$defs'].get('PrivatePlaytestEntryManifest')
        self.assertIsNotNone(manifest, 'private ingress manifest is missing')
        self.assertEqual(manifest['properties']['sources']['minItems'], 1)
        self.assertEqual(manifest['properties']['sources']['maxItems'], 1)
        self.assertEqual(set(self.schema['$defs']['SourceRef']['properties']), {'sourceId', 'sourceRevision', 'contentHash', 'governanceRevision'})

    def test_public_context_projection_is_optional_for_starter_and_never_private(self):
        historical = stage_document('856', 'schema')['$defs']
        for name in ('PublicActorContextPack', 'DirectorContextPack'):
            value = historical[name]
            self.assertEqual(value['properties'].get('contentProjection'), {'$ref': '#/$defs/PlaytestContextProjection'})
            self.assertNotIn('contentProjection', value['required'])
        self.assertNotIn('contentProjection', historical['PrivateActorContextPack']['properties'])
        self.assertEqual(self.schema['$defs'].get('PrivatePlaytestIngressSourceKind', {}).get('const'), 'content_playtest_projection')

        live = self.schema['$defs']
        legacy = '#/$defs/PlaytestContextProjection'
        advanced = [
            '#/$defs/PlaytestContextProjectionV5',
            '#/$defs/ApprovedExperimentContextProjectionV1',
            '#/$defs/ApprovedExperimentContextProjectionV2',
        ]
        for name in ('PublicActorContextPack', 'DirectorContextPack', 'PrivateActorContextPack'):
            allowed = advanced if name == 'PrivateActorContextPack' else [legacy, *advanced]
            self.assertEqual(live[name]['properties']['contentProjection'], {
                'oneOf': [{'$ref': ref} for ref in allowed],
            })
            self.assertNotIn('contentProjection', live[name]['required'])

    def test_positive_and_rejected_goldens_use_actual_schema(self):
        corpus = self.corpus()
        self.assertEqual(len(corpus['positive']), 25)
        self.assertEqual(len(corpus['negative']), 24)
        for row in corpus['positive'] + corpus['negative']:
            with self.subTest(case=row['id']):
                accepted = self.validator(row['schema'].split('/')[-1]).is_valid(row['value'])
                self.assertEqual(accepted, row in corpus['positive'])

    def test_fingerprints_and_grant_etag_bind_original_target_and_if_match(self):
        corpus = self.corpus()
        values = {r['id']: r['value'] for r in corpus['positive']}
        pairs = [('grantCreateFingerprint', 'create-request', 'create-original-query', 'dreamecho.private_playtest.grant.create.v1'),
                 ('grantRevokeFingerprint', 'revoke-request', 'revoke-original-query', 'dreamecho.private_playtest.grant.revoke.v1'),
                 ('worldCreateFingerprint', 'world-create-request', 'world-original-query', 'dreamecho.private_playtest.world.create.v1')]
        for golden, request, query, kind in pairs:
            envelope = {'kind': kind, 'targetId': values[query]['targetId'], 'request': values[request]}
            if golden == 'grantRevokeFingerprint':
                envelope['ifMatch'] = values['create-located']['receipt']['etag']
            self.assertEqual(digest(envelope), corpus['digests'][golden])
            changed = {**envelope, 'targetId': values['entry-zero-session-epoch']['binding']['scope']['instanceId']}
            self.assertNotEqual(digest(changed), corpus['digests'][golden])
        grant = values['create-located']['receipt']['grant']
        raw = hashlib.sha256(rfc8785.dumps({'kind': 'dreamecho.private_playtest.grant_etag.v1', 'grant': grant, 'grantRevision': 1})).digest()
        self.assertEqual('"de-playtest-' + base64.urlsafe_b64encode(raw).decode().rstrip('=') + '"', corpus['digests']['grantEntityTag1'])
        entry = values['entry-zero-session-epoch']
        self.assertEqual(entry['ingressSource']['contentHash'], digest(entry['projection']))
        self.assertEqual(entry['sourceManifest']['manifestHash'], digest({k: v for k, v in entry['sourceManifest'].items() if k != 'manifestHash'}))

    def test_pure_hash_inputs_are_closed_typed_and_not_http_witness_bodies(self):
        names = {'PrivatePlaytestGrantCreateFingerprintInput', 'PrivatePlaytestGrantRevokeFingerprintInput',
                 'PrivatePlaytestWorldCreateFingerprintInput', 'PrivatePlaytestGrantEtagInput',
                 'PrivatePlaytestContentVersionInput', 'PrivatePlaytestEntryBindingHashInput',
                 'PrivatePlaytestViewerBindingHashInput', 'PrivatePlaytestPairingBindingInput'}
        self.assertTrue(names <= self.schema['$defs'].keys(), 'pure hash input types must be canonical')
        for name, row in self.corpus()['hashInputs'].items():
            with self.subTest(input=name):
                self.assertIn(name, names)
                self.assertTrue(self.validator(name).is_valid(row['value']))
                self.assertFalse(self.validator(name).is_valid({**row['value'], 'idempotencyKey': 'not-in-fingerprint-input'}))
                self.assertEqual(digest(row['value']), row['expectedDigest'])
        pairing = self.schema['$defs']['PrivatePlaytestPairingBindingInput']['properties']
        self.assertTrue({'coreLogin', 'issuerMembershipId', 'viewerMembershipId', 'pairingConfigurationHash'} <= pairing.keys())
        viewer = self.schema['$defs']['PrivatePlaytestViewerBindingHashInput']['properties']
        self.assertTrue({'issuerControlRevision', 'viewerControlRevision'} <= viewer.keys())
        self.assertEqual(viewer['issuerSessionEpoch'], {'$ref': '#/$defs/Counter'})
        self.assertEqual(viewer['viewerSessionEpoch'], {'$ref': '#/$defs/Counter'})
        for name in ('CreatePrivatePlaytestGrantRequest', 'RevokePrivatePlaytestGrantRequest', 'CreatePrivatePlaytestWorldRequest', 'PrivatePlaytestGrantMetadata'):
            self.assertTrue({'coreLogin', 'issuerMembershipId', 'viewerMembershipId', 'pairing'} .isdisjoint(self.schema['$defs'][name]['properties']))
        corpus = self.corpus()
        entry = next(r['value'] for r in corpus['positive'] if r['id'] == 'entry-zero-session-epoch')
        receipt = next(r['value']['receipt'] for r in corpus['positive'] if r['id'] == 'create-located')
        self.assertEqual(receipt['grant']['viewerBindingHash'], corpus['hashInputs']['PrivatePlaytestViewerBindingHashInput']['expectedDigest'])
        self.assertEqual(entry['binding']['bindingHash'], corpus['hashInputs']['PrivatePlaytestEntryBindingHashInput']['expectedDigest'])
        self.assertEqual(entry['binding']['contentVersion'], corpus['hashInputs']['PrivatePlaytestContentVersionInput']['expectedDigest'])

    def test_original_world_is_revision_zero_while_entry_revision_is_current(self):
        result = next(r['value'] for r in self.corpus()['positive'] if r['id'] == 'world-original-current-revision4')
        self.assertEqual(result['receipt']['instance']['revision'], 0)
        self.assertEqual(result['entryView']['worldRevision'], 4)
        self.assertTrue(self.validator('PrivatePlaytestWorldLocated').is_valid(result))
        altered = copy.deepcopy(result)
        altered['receipt']['instance']['revision'] = 4
        self.assertFalse(self.validator('PrivatePlaytestWorldLocated').is_valid(altered))
        self.assertFalse(self.validator('PrivatePlaytestWorldCreationReceipt').is_valid({**result['receipt'], 'turnId': 'de_turn_' + '0' * 26}))

    def test_finite_errors_are_registered_without_body_or_retry_authority(self):
        entries = {
            'DREAMECHO_PRIVATE_PLAYTEST_UNAVAILABLE': {'reason': 'private_playtest_unavailable'},
            'DREAMECHO_PRIVATE_PLAYTEST_UNSUPPORTED_CONTENT': {'reason': 'private_playtest_unsupported_content', 'violation': 'projection_size'},
            'DREAMECHO_PRIVATE_PLAYTEST_LIMIT': {'reason': 'private_playtest_limit', 'limit': 'accepted_turns', 'maximum': 16},
            'DREAMECHO_PRIVATE_PLAYTEST_ETAG_CONFLICT': {'reason': 'private_playtest_etag_conflict'},
            'DREAMECHO_PRIVATE_PLAYTEST_GRANT_CONSUMED': {'reason': 'private_playtest_grant_consumed'},
            'DREAMECHO_PRIVATE_PLAYTEST_DEVELOPMENT_ONLY': {'reason': 'private_playtest_development_only'},
        }
        validator = self.validator('ProblemDetails')
        for code, details in entries.items():
            with self.subTest(error=code):
                self.assertIn(code, self.schema['$defs']['ErrorCode']['enum'])
                problem = {'type': 'urn:dreamecho:problem:private-playtest', 'title': 'Private playtest unavailable',
                    'status': 409, 'errorCode': code, 'requestId': 'de_request_' + '0' * 26, 'retryable': False, 'details': details}
                self.assertTrue(validator.is_valid(problem))
                problem['details'] = {**details, 'definition': {}}
                self.assertFalse(validator.is_valid(problem))

