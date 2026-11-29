"""Exact two-object L11 inverse; no R30/V4/Runtime definition is removed."""
import copy
EXACT_LOGICAL_ERASURE_OBJECTS = {'before': {'CharacterAssetErased': {'type': 'object',
                                     'additionalProperties': False,
                                     'properties': {'availability': {'const': 'erased'},
                                                    'metadata': {'$ref': '#/$defs/CharacterAssetMetadata'},
                                                    'erasedAt': {'$ref': '#/$defs/UtcTimestamp'}},
                                     'required': ['availability', 'metadata', 'erasedAt']},
            'CharacterAssetSnapshot': {'oneOf': [{'$ref': '#/$defs/CharacterAssetAvailable'},
                                                 {'$ref': '#/$defs/CharacterAssetErased'}],
                                       'x-dreamecho-erasure-policy': {'archive': 'Archival retains readable '
                                                                                 'definition/history; it '
                                                                                 'prohibits new references '
                                                                                 'and updates without '
                                                                                 'implying erasure.',
                                                                      'explicitErasure': 'A verified erased '
                                                                                         'snapshot is an '
                                                                                         'owner-scoped '
                                                                                         'body-hash '
                                                                                         'suppression fact. '
                                                                                         'All cached '
                                                                                         'same-owner '
                                                                                         'definitions with '
                                                                                         'that exact '
                                                                                         'contentHash must '
                                                                                         'be retired; '
                                                                                         'downstream '
                                                                                         'registered draft '
                                                                                         'dependencies are '
                                                                                         'suppressed by '
                                                                                         'Core.',
                                                                      'denial': '403, 404, timeout, '
                                                                                'malformed response, and '
                                                                                'archive status never '
                                                                                'establish a permanent '
                                                                                'erasure fact.',
                                                                      'recovery': 'A shared contentHash or a '
                                                                                  'current head never proves '
                                                                                  'another original '
                                                                                  'operation committed. Only '
                                                                                  'an exact '
                                                                                  'operationType/targetId/idempotencyKey/requestFingerprint '
                                                                                  'receipt settles that '
                                                                                  'original.'}}},
 'after': {'CharacterAssetErased': {'type': 'object',
                                    'additionalProperties': False,
                                    'properties': {'availability': {'const': 'erased'},
                                                   'metadata': {'$ref': '#/$defs/CharacterAssetMetadata'},
                                                   'erasedAt': {'$ref': '#/$defs/UtcTimestamp'},
                                                   'erasureScope': {'$ref': '#/$defs/ContentErasureScope'}},
                                    'required': ['availability', 'metadata', 'erasedAt'],
                                    'x-dreamecho-policy': {'legacyExactShapeWithoutScope': 'availability+metadata+erasedAt; '
                                                                                           'omission retains '
                                                                                           'legacy '
                                                                                           'owner_body_hash '
                                                                                           'semantics '
                                                                                           'without changing '
                                                                                           'old bytes',
                                                           'explicitScope': 'If present must be '
                                                                            'logical_revision or '
                                                                            'owner_body_hash. New '
                                                                            'generation-derived logical '
                                                                            'erasures always include '
                                                                            'logical_revision and exact '
                                                                            'typed metadata. '
                                                                            'Unknown/null/non-string scope '
                                                                            'is invalid.',
                                                           'scopeMeaning': 'logical_revision affects only '
                                                                           'exact '
                                                                           'owner+characterAssetId+revision+contentHash '
                                                                           'and its known DAG descendants; '
                                                                           'equal bytes in independent '
                                                                           'originals are not a dependency. '
                                                                           'Explicit owner_body_hash retains '
                                                                           'prior full owner hash erasure.',
                                                           'bodyAvailability': 'Metadata/original knowledge '
                                                                               'does not authorize restoring '
                                                                               'any erased body or old '
                                                                               'generation task.'}},
           'CharacterAssetSnapshot': {'oneOf': [{'$ref': '#/$defs/CharacterAssetAvailable'},
                                                {'$ref': '#/$defs/CharacterAssetErased'}],
                                      'x-dreamecho-erasure-policy': {'archive': 'Archival retains readable '
                                                                                'definition/history; it '
                                                                                'prohibits new references '
                                                                                'and updates without '
                                                                                'implying erasure.',
                                                                     'explicitErasure': 'The exact legacy '
                                                                                        'erased shape '
                                                                                        'without '
                                                                                        'erasureScope, or '
                                                                                        'explicit '
                                                                                        'owner_body_hash, '
                                                                                        'retains '
                                                                                        'owner-scoped '
                                                                                        'body-hash '
                                                                                        'suppression. Only '
                                                                                        'these facts retire '
                                                                                        'every cached '
                                                                                        'same-owner '
                                                                                        'definition with '
                                                                                        'that hash.',
                                                                     'denial': '403, 404, timeout, malformed '
                                                                               'response, and archive status '
                                                                               'never establish a permanent '
                                                                               'erasure fact.',
                                                                     'recovery': 'A shared contentHash or a '
                                                                                 'current head never proves '
                                                                                 'another original operation '
                                                                                 'committed. Only an exact '
                                                                                 'operationType/targetId/idempotencyKey/requestFingerprint '
                                                                                 'receipt settles that '
                                                                                 'original.',
                                                                     'logicalRevision': 'An explicit '
                                                                                        'logical_revision '
                                                                                        'erasure retires '
                                                                                        'only its exact '
                                                                                        'owner+characterAssetId+revision+contentHash '
                                                                                        'and known '
                                                                                        'registered '
                                                                                        'descendants. '
                                                                                        'Equal-byte '
                                                                                        'independent '
                                                                                        'originals remain '
                                                                                        'authorized; no '
                                                                                        'missing or unknown '
                                                                                        'scope is '
                                                                                        'interpreted as '
                                                                                        'logical.'}}}}

def restore_pre_logical_character_erasure_definitions(definitions):
    result = copy.deepcopy(definitions)
    for name, approved in EXACT_LOGICAL_ERASURE_OBJECTS['after'].items():
        if result.get(name) != approved:
            raise AssertionError('unapproved logical erasure object: ' + name)
        result[name] = copy.deepcopy(EXACT_LOGICAL_ERASURE_OBJECTS['before'][name])
    return result
