"""Exercise the exact signed-body Runtime exception; declaration checks only."""
from copy import deepcopy
import json
from pathlib import Path
import unittest

from scripts.dreamecho_contracts import check_security

ROOT = Path(__file__).resolve().parents[2]
PATH = '/internal/dreamecho/v1/player-tts-executions'


class PlayerMediaRuntimeSecurity(unittest.TestCase):
    def operation(self):
        document = json.loads((ROOT / 'contracts/openapi/runtime.openapi.json').read_bytes())
        operation = deepcopy(document['paths'][PATH]['post'])
        operation['requestBody']['content']['application/json']['schema'] = {
            '$ref': '#/components/schemas/PlayerMediaRuntimeRequestV1',
        }
        return operation

    def check(self, operation, path=PATH, method='post'):
        check_security(path, operation['security'], method=method, operation=operation)

    def test_current_protocol_retains_service_and_transport_authentication(self):
        self.check(self.operation())

    def test_each_exact_authorization_boundary_is_required(self):
        mutations = [
            lambda op: op.update(operationId='executePlayerImage'),
            lambda op: op['requestBody'].update(required=False),
            lambda op: op['requestBody']['content']['application/json'].update(
                schema={'$ref': '#/components/schemas/RunCapability'}),
            lambda op: op.update(parameters=[]),
            lambda op: op['parameters'][0]['schema'].update(const='text-v1'),
            lambda op: op['x-dreamecho-policy'].pop('authorization'),
        ]
        for key in ('defaultCLIEnabled', 'D0ProductionReadiness', 'publicRoute'):
            mutations.append(lambda op, key=key: op['x-dreamecho-policy'].update({key: True}))
        for index, mutate in enumerate(mutations):
            operation = self.operation()
            mutate(operation)
            with self.subTest(index=index), self.assertRaises(ValueError):
                self.check(operation)

    def test_no_anonymous_alternative_or_substitute_credential(self):
        for security in ([], [{}], [{'serviceBearer': []}], [{'mutualTLS': []}],
                         [{'serviceBearer': [], 'mutualTLS': []}, {}],
                         [{'serviceBearer': ['admin'], 'mutualTLS': []}],
                         [{'principalBearer': [], 'mutualTLS': []}]):
            operation = self.operation()
            operation['security'] = security
            with self.subTest(security=security), self.assertRaises(ValueError):
                self.check(operation)

    def test_exception_does_not_expand_to_other_methods_or_internal_paths(self):
        for path, method in ((PATH, 'get'), (PATH + '/replay', 'post'),
                             ('/internal/dreamecho/v1/image-executions', 'post')):
            with self.subTest(path=path, method=method), self.assertRaises(ValueError):
                self.check(self.operation(), path, method)
