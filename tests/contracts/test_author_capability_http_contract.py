"""Executable AUTHOR V2 route/security contracts; not a DB readiness assertion."""
from copy import deepcopy
import json
from pathlib import Path
import unittest
from scripts.dreamecho_contracts import check_security, check_public_role, check_versioned_namespace

ROOT = Path(__file__).resolve().parents[2]
PUBLIC = '/api/dreamecho/v2/author-capability/quotes'
RUNTIME = '/internal/dreamecho/v2/author-capability-executions'


class AuthorCapabilityHTTPContracts(unittest.TestCase):
    def test_namespace_supports_explicit_versions_without_prefix_escape(self):
        for path in (PUBLIC, RUNTIME, '/api/dreamecho/v1/worlds', '/internal/dreamecho/v12/tasks/{taskId}'):
            check_versioned_namespace(path)
        for path in ('/api/dreamecho/v0/quotes', '/api/dreamecho/v02/quotes', '/api/dreamecho/v2/', '/api/dreamecho/v2//quotes', '/api/dreamecho/v2/quotes?debug=true', '/api/other/v2/quotes', '/api/dreamecho/v2/ quotes'):
            with self.assertRaises(ValueError):
                check_versioned_namespace(path)

    def operation(self, group, path):
        return json.loads((ROOT / f'contracts/generated/{group}.openapi.json').read_bytes())['paths'][path]['post']

    def test_public_quote_requires_author_and_idempotency_and_admission_response(self):
        op = self.operation('public', PUBLIC)
        self.assertEqual(op['x-dreamecho-required-role'], 'AUTHOR')
        self.assertEqual(op['operationId'], 'createAuthorCapabilityQuoteV2')
        self.assertEqual(op['parameters'], [{'name': 'Idempotency-Key', 'in': 'header', 'required': True, 'schema': {'$ref': '#/components/schemas/IdempotencyKey'}}])
        self.assertIn('429', op['responses'])
        check_public_role(PUBLIC, op)
        check_security(PUBLIC, op['security'], method='post', operation=op)

    def test_runtime_requires_exact_independent_signed_body_protocol(self):
        op = self.operation('runtime', RUNTIME)
        check_security(RUNTIME, op['security'], method='post', operation=op)
        for mutation in (
            lambda x: x.update(operationId='executeWorld'),
            lambda x: x.update(parameters=[]),
            lambda x: x['parameters'][0].update(required=False),
            lambda x: x['parameters'][0]['schema'].update(const='other'),
            lambda x: x['requestBody'].update(required=False),
            lambda x: x['requestBody']['content']['application/json'].update(schema={'$ref': '#/components/schemas/RuntimeExecutionRequest'}),
            lambda x: x.update(security=[{'principalBearer': []}]),
            lambda x: x.update(security=[{'serviceBearer': []}, {'mutualTLS': []}]),
            lambda x: x['x-dreamecho-policy'].update(defaultEnabled=True),
            lambda x: x['x-dreamecho-policy'].update(authorization='browser assertion'),
        ):
            changed = deepcopy(op); mutation(changed)
            with self.assertRaises(ValueError):
                check_security(RUNTIME, changed['security'], method='post', operation=changed)
        for path, method in ((RUNTIME+'-other', 'post'), (RUNTIME, 'get'), (RUNTIME, None)):
            with self.assertRaises(ValueError):
                check_security(path, op['security'], method=method, operation=op)


if __name__ == '__main__': unittest.main()
