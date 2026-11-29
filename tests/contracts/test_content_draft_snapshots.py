"""Real wire-schema/codegen checks; storage erasure and authority need PostgreSQL evidence."""
from __future__ import annotations

import ast
import base64
import copy
import hashlib
import json
from pathlib import Path
import unittest

from jsonschema import Draft202012Validator, FormatChecker
import rfc8785

from scripts.dreamecho_generate import render_types

ROOT = Path(__file__).resolve().parents[2]
EXPECTED_DEFS = ('ContentDraftEntityTag', 'ContentDraftPackage', 'ContentDraftMetadata',
                 'ContentDraftAvailableSnapshot', 'ContentDraftErasedSnapshot', 'ContentDraftSnapshot',
                 'ContentDraftCreationReceipt', 'ContentPackageCreationReadQuery',
                 'ContentPackageCreationLocated', 'ContentPackageCreationNotLocated',
                 'ContentPackageCreationReadResult', 'ContentPackageCreationErased',
                 'ContentDraftCreateFingerprintInput', 'ContentDraftEtagInput')


def digest(value):
    return 'sha256:' + hashlib.sha256(rfc8785.dumps(value)).hexdigest()


def fixture():
    package = json.loads((ROOT / 'contracts/examples/accepted/ContentPackage.json').read_text('utf-8'))
    zero = dict.fromkeys(('scopeRevision', 'sourceEpoch', 'deletionEpoch', 'suppressionEpoch', 'purposeControlRevision', 'permissionRevision'), 0)
    source = {'sources': [], 'governanceRevision': zero}
    asset = {'assets': [], 'governanceRevision': zero}
    package['definition']['sourceManifest'] = {'manifestHash': digest(source), **source}
    package['definition']['assetManifest'] = {'manifestVersion': digest(asset), **asset}
    package['revision'], package['status'] = 1, 'draft'
    package['contentHash'] = digest(package['definition'])
    metadata = {name: package[name] for name in ('packageId', 'draftId', 'revision', 'contentHash')}
    metadata['locale'] = 'en-US'
    etag_input = {'kind': 'dreamecho.content.draft_etag.v1', **metadata}
    package['etag'] = '"de-draft-' + base64.urlsafe_b64encode(hashlib.sha256(rfc8785.dumps(etag_input)).digest()).decode().rstrip('=') + '"'
    metadata['etag'] = package['etag']
    request = {'definition': package['definition'], 'locale': metadata['locale']}
    fingerprint = digest({'kind': 'dreamecho.content.package.create.v1', 'request': request})
    receipt = {'operationId': 'de_operation_' + '0' * 26, 'operationType': 'package.create',
               'targetId': 'content-packages', 'idempotencyKey': 'draft_creation_key_0001',
               'requestFingerprint': fingerprint, 'metadata': metadata, 'createdAt': '2026-10-31T00:00:00Z'}
    available = {'availability': 'available', 'package': package, 'locale': metadata['locale']}
    erased = {'availability': 'erased', 'erasureScope':'owner_body_hash', 'metadata': metadata, 'erasedAt': '2026-10-31T00:01:00Z'}
    return request, receipt, available, erased


class ContentDraftContractTests(unittest.TestCase):
    def setUp(self):
        self.schema = json.loads((ROOT / 'contracts/json-schema/dreamecho.schema.json').read_text('utf-8'))
        self.public = json.loads((ROOT / 'contracts/openapi/public.openapi.json').read_text('utf-8'))

    def validator(self, name):
        self.assertTrue(name in self.schema['$defs'], 'required draft contract is missing: ' + name)
        return Draft202012Validator({'$ref': '#/$defs/' + name, '$defs': self.schema['$defs']}, format_checker=FormatChecker())

    def test_draft_types_are_closed_and_codegen_supports_exact_unions(self):
        for name in EXPECTED_DEFS:
            self.validator(name)
        Draft202012Validator.check_schema(self.schema)
        _, python = render_types(self.schema)
        ast.parse(python)

    def test_available_and_erased_snapshots_are_disjoint_and_bodyless_after_erasure(self):
        _, _, available, erased = fixture()
        validator = self.validator('ContentDraftSnapshot')
        self.assertTrue(validator.is_valid(available))
        self.assertTrue(validator.is_valid(erased))
        for field, value in [('package', available['package']), ('definition', available['package']['definition']), ('privateText', 'must not cross this boundary')]:
            candidate = {**erased, field: value}
            self.assertFalse(validator.is_valid(candidate))
        self.assertFalse(validator.is_valid({**available, 'metadata': erased['metadata']}))

    def test_snapshot_revision_status_and_etag_are_exact(self):
        _, _, available, _ = fixture()
        validator = self.validator('ContentDraftSnapshot')
        for field, value in [('revision', 0), ('revision', 2), ('status', 'published'), ('etag', '*'), ('etag', 'W/"weak"'), ('etag', '"one","two"')]:
            candidate = copy.deepcopy(available)
            candidate['package'][field] = value
            self.assertFalse(validator.is_valid(candidate), field)

    def test_stable_creation_receipt_carries_metadata_only(self):
        _, receipt, available, _ = fixture()
        validator = self.validator('ContentDraftCreationReceipt')
        self.assertTrue(validator.is_valid(receipt))
        for field, value in [('definition', available['package']['definition']), ('snapshot', available), ('operationType', 'turn.create'), ('targetId', available['package']['packageId'])]:
            self.assertFalse(validator.is_valid({**receipt, field: value}))

    def test_hash_inputs_are_closed_and_do_not_accept_key_or_caller_authority(self):
        request, receipt, _, _ = fixture()
        value = {'kind': 'dreamecho.content.package.create.v1', 'request': request}
        validator = self.validator('ContentDraftCreateFingerprintInput')
        self.assertTrue(validator.is_valid(value))
        for field in ('idempotencyKey', 'tenantId', 'principalId', 'region', 'operationId'):
            self.assertFalse(validator.is_valid({**value, field: 'caller-selected'}))
        etag = {'kind': 'dreamecho.content.draft_etag.v1', **{key: receipt['metadata'][key] for key in ('packageId', 'draftId', 'revision', 'contentHash', 'locale')}}
        self.assertTrue(self.validator('ContentDraftEtagInput').is_valid(etag))

    def test_read_query_cannot_choose_owner_scope_or_new_write_identity(self):
        _, receipt, _, _ = fixture()
        query = {name: receipt[name] for name in ('idempotencyKey', 'requestFingerprint')}
        validator = self.validator('ContentPackageCreationReadQuery')
        self.assertTrue(validator.is_valid(query))
        for field in ('tenantId', 'principalId', 'region', 'operationId', 'newIdempotencyKey', 'definition'):
            self.assertFalse(validator.is_valid({**query, field: 'untrusted'}), field)

    def test_located_requires_original_receipt_and_erasure_safe_snapshot(self):
        _, receipt, available, erased = fixture()
        validator = self.validator('ContentPackageCreationReadResult')
        for snapshot in (available, erased):
            self.assertTrue(validator.is_valid({'kind': 'located', 'receipt': receipt, 'snapshot': snapshot}))
        self.assertTrue(validator.is_valid({'kind': 'not_located', 'resultIsNoncommitProof': False}))
        self.assertFalse(validator.is_valid({'kind': 'not_located', 'resultIsNoncommitProof': True}))
        self.assertFalse(validator.is_valid({'kind': 'located', 'latestDraft': available}))

    def test_410_is_a_committed_erased_proof_not_an_available_body(self):
        _, receipt, available, erased = fixture()
        validator = self.validator('ContentPackageCreationErased')
        self.assertTrue(validator.is_valid({'kind': 'located', 'receipt': receipt, 'snapshot': erased}))
        self.assertFalse(validator.is_valid({'kind': 'located', 'receipt': receipt, 'snapshot': available}))

    def test_public_create_keeps_201_and_declares_author_read_only_routes(self):
        create = self.public['paths']['/api/dreamecho/v1/content-packages']['post']
        self.assertEqual(create['responses']['201']['content']['application/json']['schema']['$ref'].split('/')[-1], 'ContentPackage')
        self.assertIn('410', create['responses'])
        self.assertEqual(create['responses']['410']['content']['application/json']['schema']['$ref'].split('/')[-1], 'ContentPackageCreationErased')
        for path, method, operation, response in [
            ('/api/dreamecho/v1/content-packages/{packageId}', 'get', 'getContentPackage', 'ContentDraftSnapshot'),
            ('/api/dreamecho/v1/content-package-creation-read-queries', 'post', 'readContentPackageCreation', 'ContentPackageCreationReadResult'),
        ]:
            self.assertTrue(path in self.public['paths'], 'required draft route is missing: ' + path)
            endpoint = self.public['paths'][path][method]
            self.assertEqual(endpoint['operationId'], operation)
            self.assertTrue(endpoint['x-dreamecho-read-only'])
            self.assertTrue(endpoint['x-dreamecho-nonmutating'])
            self.assertFalse(any(p['name'] == 'Idempotency-Key' for p in endpoint['parameters']))
            self.assertEqual(endpoint['responses']['200']['content']['application/json']['schema']['$ref'].split('/')[-1], response)
            self.assertEqual(endpoint['x-dreamecho-required-role'], 'AUTHOR')
            self.assertEqual(endpoint['responses']['200']['headers']['Cache-Control']['schema']['const'], 'no-store')
        self.assertEqual(create['x-dreamecho-required-role'], 'AUTHOR')

    def test_draft_budget_and_suppression_errors_have_finite_bodyless_details(self):
        expected = {'requestBodyBytes': 1048576, 'canonicalDefinitionBytes': 983040,
                    'canonicalResponseBytes': 1048576, 'onExceeded': 'reject_whole_request_422'}
        create = self.public['paths']['/api/dreamecho/v1/content-packages']['post']
        self.assertEqual(create.get('x-dreamecho-content-budgets'), expected)
        self.assertIn('DREAMECHO_CONTENT_DRAFT_INVALID', self.schema['$defs']['ErrorCode']['enum'])
        self.assertIn('DREAMECHO_CONTENT_SUPPRESSED', self.schema['$defs']['ErrorCode']['enum'])
        validator = self.validator('ContentDraftSizeDetails')
        for reason, limit in [('request_too_large', 1048576), ('definition_too_large', 983040), ('response_too_large', 1048576)]:
            self.assertTrue(validator.is_valid({'reason': reason, 'limitBytes': limit}))
            self.assertFalse(validator.is_valid({'reason': reason, 'limitBytes': limit - 1}))
        self.assertFalse(validator.is_valid({'reason': 'definition_too_large', 'limitBytes': 983040, 'definition': 'private'}))

    def test_generic_queries_only_advertise_the_supported_turn_target(self):
        original = {'operationType': 'turn.create', 'targetId': 'de_branch_' + '0' * 26, 'payloadHash': 'sha256:' + 'a' * 64}
        validator = self.validator('OperationRecoveryQuery')
        for selected in [dict(kind='operation_id', operationId='de_operation_' + '0' * 26),
                         dict(kind='idempotency_key', originalIdempotencyKey='original_turn_key_0001'),
                         dict(kind='client_message', clientMessageId='de_clientmsg_' + '0' * 26)]:
            query = {**original, **selected}
            self.assertTrue(validator.is_valid(query))
            self.assertFalse(validator.is_valid({**query, 'operationType': 'package.create'}))
            self.assertFalse(validator.is_valid({**query, 'targetId': 'content-packages'}))

    def test_generic_recovered_status_and_result_are_correlated_to_turn(self):
        identity = {'operationId': 'de_operation_' + '0' * 26, 'operationType': 'turn.create',
                    'idempotencyKey': 'original_turn_key_0001', 'ownerPrincipalId': 'de_principal_' + '0' * 26,
                    'sessionEpoch': 0, 'targetId': 'de_branch_' + '0' * 26, 'payloadHash': 'sha256:' + 'a' * 64}
        value = {'kind': 'located', 'operation': identity, 'runId': 'de_run_' + '0' * 26,
                 'status': 'accepted', 'receipt': {'kind': 'pending'}}
        validator = self.validator('OperationRecovered')
        self.assertTrue(validator.is_valid(value))
        self.assertFalse(validator.is_valid({**value, 'status': 'committed'}))
        self.assertFalse(validator.is_valid({key: item for key, item in value.items() if key != 'runId'}))
        self.assertFalse(validator.is_valid({**value, 'operation': {**identity, 'operationType': 'package.create'}}))
        # Other APIs may still identify non-turn operations; only this recovery path narrows.
        self.assertTrue(self.validator('OperationIdentity').is_valid({**identity, 'operationType': 'package.create', 'targetId': 'content-packages'}))


if __name__ == '__main__':
    unittest.main()
