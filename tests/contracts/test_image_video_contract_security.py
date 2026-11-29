"""Pin the visual Runtime's independent signed-body security exception."""
from copy import deepcopy
import unittest

from scripts.dreamecho_contracts import check_security

PATH = '/internal/dreamecho/v2/image-video-executions'
AUTHORIZATION = ('Independent HMAC visual V2 grant in the closed body; exact original '
                 'once-consumed dispatch, action and supplier binding, never a World '
                 'runCapability or browser session.')


def operation():
    return {
        'operationId': 'executeImageVideoV2',
        'x-dreamecho-required-role': 'CORE_SERVICE',
        'security': [{'serviceBearer': [], 'mutualTLS': []}],
        'parameters': [{'name': 'X-DreamEcho-Runtime-Result', 'in': 'header',
                        'required': True, 'schema': {'type': 'string', 'const': 'image-video-v2'}}],
        'requestBody': {'required': True, 'content': {'application/json': {'schema': {
            '$ref': '#/components/schemas/ImageVideoRuntimeRequestV2'}}}},
        'x-dreamecho-policy': {'authorization': AUTHORIZATION, 'defaultEnabled': False,
                               'D0ProductionReadiness': False, 'publicRoute': False},
    }


class ImageVideoRuntimeSecurity(unittest.TestCase):
    def test_exact_signed_body_exception(self):
        op = operation()
        check_security(PATH, op['security'], method='post', operation=op)

    def test_rejects_protocol_and_authentication_mutations(self):
        mutations = {
            'operation': lambda x: x.update(operationId='executeOther'),
            'role': lambda x: x.update({'x-dreamecho-required-role': 'AUTHOR'}),
            'schema': lambda x: x['requestBody']['content']['application/json'].update(schema={'$ref': '#/components/schemas/Other'}),
            'body_optional': lambda x: x['requestBody'].update(required=False),
            'header_missing': lambda x: x.update(parameters=[]),
            'header_name': lambda x: x['parameters'][0].update(name='Other'),
            'header_optional': lambda x: x['parameters'][0].update(required=False),
            'header_location': lambda x: x['parameters'][0].update({'in': 'query'}),
            'header_value': lambda x: x['parameters'][0]['schema'].update(const='image-video-v1'),
            'header_type': lambda x: x['parameters'][0]['schema'].update(type='integer'),
            'header_extra': lambda x: x['parameters'].append({'name': 'extra'}),
            'authorization': lambda x: x['x-dreamecho-policy'].update(authorization='browser session'),
            'default_enabled': lambda x: x['x-dreamecho-policy'].update(defaultEnabled=True),
            'production': lambda x: x['x-dreamecho-policy'].update(D0ProductionReadiness=True),
            'public': lambda x: x['x-dreamecho-policy'].update(publicRoute=True),
            'anonymous': lambda x: x.update(security=[{}]),
            'or': lambda x: x.update(security=[{'serviceBearer': []}, {'mutualTLS': []}]),
            'missing_tls': lambda x: x.update(security=[{'serviceBearer': []}]),
            'missing_service': lambda x: x.update(security=[{'mutualTLS': []}]),
            'extra_scheme': lambda x: x.update(security=[{'serviceBearer': [], 'mutualTLS': [], 'principalBearer': []}]),
            'scopes': lambda x: x.update(security=[{'serviceBearer': ['read'], 'mutualTLS': []}]),
        }
        for name, mutate in mutations.items():
            with self.subTest(name=name):
                op = deepcopy(operation())
                mutate(op)
                with self.assertRaises(ValueError):
                    check_security(PATH, op['security'], method='post', operation=op)

    def test_rejects_wrong_method_endpoint_and_version(self):
        op = operation()
        for path, method in ((PATH, 'get'), (PATH, None), (PATH + '-other', 'post'),
                             (PATH.replace('/v2/', '/v1/'), 'post'),
                             (PATH.replace('/v2/', '/v3/'), 'post')):
            with self.subTest(path=path, method=method), self.assertRaises(ValueError):
                check_security(path, op['security'], method=method, operation=op)


if __name__ == '__main__':
    unittest.main()
