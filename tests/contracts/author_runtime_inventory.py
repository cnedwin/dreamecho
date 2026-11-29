"""Exact additive AUTHOR Runtime view; never alters either authoring inverse."""
import copy


AUTHOR_RUNTIME_DEFS = frozenset({
    'AuthorRuntimeCharacterBaselineV1',
    'AuthorRuntimeWorldBaselineV1',
    'AuthorRuntimeEditorBaselineV1',
    'AuthorRuntimeInputReferenceV1',
    'AuthorRuntimeResultReferenceV1',
    'AuthorRuntimeDirectReferenceV1',
    'AuthorRuntimeContextV1',
    'AuthorRuntimeTextAuthorizationV1',
    'AuthorRuntimeTextExecutionRequestV1',
    'AuthorRuntimeTextResultBindingV1',
    'AuthorRuntimeTextExecutionProposedV1',
    'AuthorRuntimeTextExecutionNoCandidateV1',
    'AuthorRuntimeTextExecutionResultV1',
})
AUTHOR_RUNTIME_PATH = '/internal/dreamecho/v1/author-text-executions'
AUTHOR_RUNTIME_OPERATION_ID = 'dreamechoExecuteAuthorTextRuntime'


def without_author_runtime_definitions(definitions):
    missing = AUTHOR_RUNTIME_DEFS - definitions.keys()
    if missing:
        raise AssertionError('missing declared AUTHOR Runtime definitions: ' + repr(sorted(missing)))
    return copy.deepcopy({name: body for name, body in definitions.items() if name not in AUTHOR_RUNTIME_DEFS})


def assert_author_runtime_operation(case, layer, path, method, operation, definitions):
    """Assert this exact body-authorized private protocol, not a generic skip.

    These are declaration checks. Actual HMAC validation and durable one-shot
    consumption are independently implemented/tested by Runtime and Core.
    """
    case.assertEqual((layer, path, method, operation['operationId']),
                     ('runtime', AUTHOR_RUNTIME_PATH, 'post', AUTHOR_RUNTIME_OPERATION_ID))
    case.assertEqual(operation['security'], [{'serviceBearer': [], 'mutualTLS': []}])
    case.assertEqual(operation.get('parameters', []), [])
    case.assertEqual(operation['requestBody'], {
        'required': True,
        'content': {'application/json': {'schema': {
            '$ref': '../json-schema/dreamecho.schema.json#/$defs/AuthorRuntimeTextExecutionRequestV1',
        }}},
    })
    case.assertEqual(set(operation['responses']), {'200', '400', '401', '403', '404', '409', '503'})
    response = operation['responses']['200']
    case.assertEqual(response['content'], {'application/json': {'schema': {
        '$ref': '../json-schema/dreamecho.schema.json#/$defs/AuthorRuntimeTextExecutionResultV1',
    }}})
    case.assertEqual(response['headers']['X-DreamEcho-Runtime-Result'], {
        'required': True, 'schema': {'type': 'string', 'const': 'author-text-v1'},
    })
    case.assertEqual(operation['x-dreamecho-policy'], {
        'authorization': 'Independent HMAC AUTHOR grant in the closed body; not a World runCapability/header or browser session.',
        'defaultCLIEnabled': False, 'D0ProductionReadiness': False, 'publicRoute': False,
    })
    authorization = definitions['AuthorRuntimeTextAuthorizationV1']
    case.assertIs(authorization['additionalProperties'], False)
    case.assertEqual(set(authorization['properties']), set(authorization['required']))
    for name, literal in (
        ('schemaVersion', '1'),
        ('kind', 'dreamecho.author_runtime.text_consumption.v1'),
        ('audience', 'dreamecho-author-runtime'),
        ('permission', 'authoring.text.generate'),
        ('adapterKey', 'dreamecho_author_runtime_text_v1'),
    ):
        case.assertEqual(authorization['properties'][name], {'type': 'string', 'const': literal})
    policy = authorization['x-dreamecho-policy']
    case.assertEqual(policy['proof'], {
        'algorithm': 'HMAC-SHA-256', 'canonicalization': 'RFC8785', 'encoding': 'UTF-8',
        'output': 'base64url without padding', 'authorizationOmitKeys': ['proof'],
    })
    case.assertIn('one-shot durable consumption', policy['CoreOnly'])
    case.assertIs(policy['noWorldIdentity'], True)
    case.assertIs(policy['noLocalSyntheticDispatchReuse'], True)
    request_policy = definitions['AuthorRuntimeTextExecutionRequestV1']['x-dreamecho-policy']
    case.assertEqual(request_policy['internalPath'], AUTHOR_RUNTIME_PATH)
    case.assertEqual(request_policy['method'], 'POST')
    case.assertEqual(request_policy['publicRouteDelta'], 0)
    case.assertIs(request_policy['defaultCLIEnabled'], False)
