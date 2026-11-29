"""Strict inverse of the frozen World editor V5 layer; no live-schema authority.

Source: work/world-editor-b/frozen/world-authoring-contract-patch-v3.json
SHA256 316909afa5d8b3445e4ab28d4cb720ae9acfe1abff9fb046e12fcbbeb4e355a1
and work/player-completion/player-reader-increment.json
SHA256 44d6a5f1922fee80606dd90f69f69553d6b02296bdf03a03b4bf7a5439d7b560.
"""
import copy
import hashlib
import json

DEFINITION_HASHES = {'ContentWorldAuthoringSourceV1': '326fa99188908ca88ba44a2a46e24fc295639433f521754b4a1f03fe2ec128bd',
 'ContentWorldAuthoringV1': 'a6a6e57f6017a4c0283526d9866e6a45099f7f8e9a72ac137ebf5a2012ef4456',
 'ContentWorldGameplayV1': '55d0fcd23571ec05a64aed2a0d6cd4f7b7d4dacbc23c510aca20e75af987712f',
 'ContentWorldHotspotV1': 'c95f5a96aafadcaa5fb3095de407ff317a5ced9e5275a14c249b9c25b8fcf4ce',
 'ContentWorldItemV1': '36efa8effd959782dfd66fcac7f75253d4141a7bee47b2d2ab9a9db5b11ee1d0',
 'ContentWorldLocationDetailsV1': '1e55a951b14ff0c303e3d4f81cc4a28d02116d5b4b1672c25f03a400e67bba8c',
 'ContentWorldMediaDeclarationV1': '6b825d365ed487c6c69b940eb1e14285c56e856f78680c5dde99b73ff35f84af',
 'ContentWorldOpeningLineV1': '449859444febd8de1f3f9010bb2656fc02d1e64514a65090d269bb1a7c751bce',
 'ContentWorldOpeningV1': 'e8115a68fe88134c60817230acdf985506fbab4888a1affb8744ccc511997952',
 'ContentWorldRelationshipRuleV1': '95d8948ba083b21cf44ac76aebadf0d9e95e68b8f66bbadfbc9fc5502400560b',
 'ContentWorldSourceCastBindingV1': 'ee7d4fb957dd16e3a51e92516019a4825d6c7cfbceeeef2de407a41b667654d4',
 'ContentWorldSourceSceneBindingV1': '41c01166aab788b71518d15a3344f7007336be93f72b70794d64a089adac8b84',
 'ContentWorldStatusItemV1': '994082e529fb62e804befb5285aa8633ae14f7faed09a406e66d0dee5e2fac6e',
 'PrivatePlaytestCompatibilityRequirementsV5': 'df73e36342d75ca17a2dc9f8c8d772540a2fc7fbe20c83dd1d74367ae77bc3da',
 'PrivatePlaytestCompilerPolicyV5': '3f6127fe7577241b8d58f40f310dc6d3d3f0b957f8bf247a0d4fb9cacf8f9576',
 'PrivatePlaytestLimitsV5': '7018ae451294bc71760aa49f653987fa14ca3531f30529b1cfeb8311ed2733a7',
 'PublicPlaytestOpeningLineV5': '1aaafa64e4b86b6a82d46188f2b1d5494852d71d55df6a1edac0fb3ab40aa9de',
 'PublicPlaytestOpeningV5': '454c8ed857c844f7a9e6e7e19c2f845fd78c9e172df04cd609c31da787acdd49',
 'PublicPlaytestProjectionV5': '70c12f4146f36d5788bde4c9244dbcc91b07125e300d1ecdd3c4150fab8dbf0a',
 'PublicPlaytestSceneV5': '6ca7b75740e2b0f823eab48d2ad50f71f3e3c36181cf7de03db458db17cf39d5',
 'PublicPlaytestWorldStoryV5': '5bc32c9d2f98d31ec4a36591124dee5bd305ad7c98908d94eeea6f60de663cae',
 'WorldSourceArchiveAvailableV1': '014364fbde5d49cea21cd6dbb92c0273a5a606e60f580470510264e132510a97',
 'WorldSourceArchiveErasureRequestV1': 'c09bab3aeffdf467300df91233d7cbf393b38ba3d28d9a2d4e32aa5aaca91d86',
 'WorldSourceArchiveErasureV1': '80dd0152d0e3b8fa8708a637bc4eaaf8e7632a49dd88b109e694976b631efe61',
 'WorldSourceArchiveInputV1': '1ce32afa1f9318eb74d58dd6e0297dc91459773e2fa5ade75ecc51f724156e0a',
 'WorldSourceArchiveMetadataV1': '50e915fab1441cd875f88e23c49891bbb2001df12ffee7af3c56ac88537bd8f5',
 'WorldSourceArchiveNoneV1': 'df45965625a3824e44296a45c35fcb9b7454500407582158ba6cac66b0012f25',
 'WorldSourceArchiveReadQueryV1': '5f8b9de6d75f21413a9b9a72e4b1a67cd2b5140f6ab8b6e3fffcd14417ecffb9',
 'WorldSourceArchiveSnapshotV1': 'ec1977280bcb611be035d09e2783017545b585a859eb48d9af589106d198369f',
 'WorldSourceArchiveUnavailableV1': '0dc1d675907528a62785984bca27716a9fa08215f88c0fa971a83de8ce483b6e'}
SLOTS = [{'after': {'additionalProperties': False,
            'properties': {'assetManifest': {'$ref': '#/$defs/AssetManifest'},
                           'characterReferences': {'description': 'Optional exact character-asset '
                                                                  'dependencies, unique '
                                                                  'characterId by Core semantic '
                                                                  'admission. Each characterId '
                                                                  'names an existing package '
                                                                  'character slot; asset IDs never '
                                                                  'become runtime actor IDs. '
                                                                  'Owner/current eligibility, '
                                                                  'exact revision/hash and '
                                                                  'references are rechecked by '
                                                                  'Content. Old definitions '
                                                                  'omitting this field retain '
                                                                  'their original bytes and '
                                                                  'hashes.',
                                                   'items': {'$ref': '#/$defs/ContentCharacterReference'},
                                                   'maxItems': 64,
                                                   'minItems': 0,
                                                   'type': 'array'},
                           'characters': {'items': {'$ref': '#/$defs/ContentCharacter'},
                                          'maxItems': 64,
                                          'minItems': 0,
                                          'type': 'array'},
                           'compatibilityRequirements': {'$ref': '#/$defs/CompatibilityRequirements'},
                           'entrySceneId': {'$ref': '#/$defs/SceneId'},
                           'scenes': {'items': {'$ref': '#/$defs/ContentScene'},
                                      'maxItems': 128,
                                      'minItems': 0,
                                      'type': 'array'},
                           'schemaVersion': {'$ref': '#/$defs/SchemaVersion'},
                           'sourceManifest': {'$ref': '#/$defs/SourceManifest'},
                           'synopsis': {'maxLength': 8192, 'minLength': 1, 'type': 'string'},
                           'title': {'maxLength': 256, 'minLength': 1, 'type': 'string'},
                           'worldAuthoring': {'$ref': '#/$defs/ContentWorldAuthoringV1'}},
            'required': ['schemaVersion',
                         'title',
                         'synopsis',
                         'characters',
                         'scenes',
                         'assetManifest',
                         'sourceManifest',
                         'compatibilityRequirements'],
            'type': 'object'},
  'before': {'additionalProperties': False,
             'properties': {'assetManifest': {'$ref': '#/$defs/AssetManifest'},
                            'characterReferences': {'description': 'Optional exact character-asset '
                                                                   'dependencies, unique '
                                                                   'characterId by Core semantic '
                                                                   'admission. Each characterId '
                                                                   'names an existing package '
                                                                   'character slot; asset IDs '
                                                                   'never become runtime actor '
                                                                   'IDs. Owner/current '
                                                                   'eligibility, exact '
                                                                   'revision/hash and references '
                                                                   'are rechecked by Content. Old '
                                                                   'definitions omitting this '
                                                                   'field retain their original '
                                                                   'bytes and hashes.',
                                                    'items': {'$ref': '#/$defs/ContentCharacterReference'},
                                                    'maxItems': 64,
                                                    'minItems': 0,
                                                    'type': 'array'},
                            'characters': {'items': {'$ref': '#/$defs/ContentCharacter'},
                                           'maxItems': 64,
                                           'minItems': 0,
                                           'type': 'array'},
                            'compatibilityRequirements': {'$ref': '#/$defs/CompatibilityRequirements'},
                            'entrySceneId': {'$ref': '#/$defs/SceneId'},
                            'scenes': {'items': {'$ref': '#/$defs/ContentScene'},
                                       'maxItems': 128,
                                       'minItems': 0,
                                       'type': 'array'},
                            'schemaVersion': {'$ref': '#/$defs/SchemaVersion'},
                            'sourceManifest': {'$ref': '#/$defs/SourceManifest'},
                            'synopsis': {'maxLength': 8192, 'minLength': 1, 'type': 'string'},
                            'title': {'maxLength': 256, 'minLength': 1, 'type': 'string'}},
             'required': ['schemaVersion',
                          'title',
                          'synopsis',
                          'characters',
                          'scenes',
                          'assetManifest',
                          'sourceManifest',
                          'compatibilityRequirements'],
             'type': 'object'},
  'path': ['ContentDefinition']},
 {'after': {'additionalProperties': False,
            'properties': {'assetManifest': {'$ref': '#/$defs/AssetManifest'},
                           'characterReferences': {'description': 'Optional exact character-asset '
                                                                  'dependencies, unique '
                                                                  'characterId by Core semantic '
                                                                  'admission. Each characterId '
                                                                  'names an existing package '
                                                                  'character slot; asset IDs never '
                                                                  'become runtime actor IDs. '
                                                                  'Owner/current eligibility, '
                                                                  'exact revision/hash and '
                                                                  'references are rechecked by '
                                                                  'Content. Old definitions '
                                                                  'omitting this field retain '
                                                                  'their original bytes and '
                                                                  'hashes.',
                                                   'items': {'$ref': '#/$defs/ContentCharacterReference'},
                                                   'maxItems': 64,
                                                   'minItems': 0,
                                                   'type': 'array'},
                           'characters': {'items': {'$ref': '#/$defs/ContentCharacter'},
                                          'maxItems': 64,
                                          'minItems': 0,
                                          'type': 'array'},
                           'compatibilityRequirements': {'$ref': '#/$defs/CompatibilityRequirements'},
                           'entrySceneId': {'$ref': '#/$defs/SceneId'},
                           'scenes': {'items': {'$ref': '#/$defs/ContentScene'},
                                      'maxItems': 128,
                                      'minItems': 0,
                                      'type': 'array'},
                           'schemaVersion': {'$ref': '#/$defs/SchemaVersion'},
                           'sourceManifest': {'$ref': '#/$defs/SourceManifest'},
                           'synopsis': {'maxLength': 65536, 'minLength': 0, 'type': 'string'},
                           'title': {'maxLength': 256, 'minLength': 1, 'type': 'string'},
                           'worldAuthoring': {'$ref': '#/$defs/ContentWorldAuthoringV1'}},
            'required': ['schemaVersion',
                         'title',
                         'synopsis',
                         'characters',
                         'scenes',
                         'assetManifest',
                         'sourceManifest',
                         'compatibilityRequirements'],
            'type': 'object'},
  'before': {'additionalProperties': False,
             'properties': {'assetManifest': {'$ref': '#/$defs/AssetManifest'},
                            'characterReferences': {'description': 'Optional exact character-asset '
                                                                   'dependencies, unique '
                                                                   'characterId by Core semantic '
                                                                   'admission. Each characterId '
                                                                   'names an existing package '
                                                                   'character slot; asset IDs '
                                                                   'never become runtime actor '
                                                                   'IDs. Owner/current '
                                                                   'eligibility, exact '
                                                                   'revision/hash and references '
                                                                   'are rechecked by Content. Old '
                                                                   'definitions omitting this '
                                                                   'field retain their original '
                                                                   'bytes and hashes.',
                                                    'items': {'$ref': '#/$defs/ContentCharacterReference'},
                                                    'maxItems': 64,
                                                    'minItems': 0,
                                                    'type': 'array'},
                            'characters': {'items': {'$ref': '#/$defs/ContentCharacter'},
                                           'maxItems': 64,
                                           'minItems': 0,
                                           'type': 'array'},
                            'compatibilityRequirements': {'$ref': '#/$defs/CompatibilityRequirements'},
                            'entrySceneId': {'$ref': '#/$defs/SceneId'},
                            'scenes': {'items': {'$ref': '#/$defs/ContentScene'},
                                       'maxItems': 128,
                                       'minItems': 0,
                                       'type': 'array'},
                            'schemaVersion': {'$ref': '#/$defs/SchemaVersion'},
                            'sourceManifest': {'$ref': '#/$defs/SourceManifest'},
                            'synopsis': {'maxLength': 65536, 'minLength': 0, 'type': 'string'},
                            'title': {'maxLength': 256, 'minLength': 1, 'type': 'string'}},
             'required': ['schemaVersion',
                          'title',
                          'synopsis',
                          'characters',
                          'scenes',
                          'assetManifest',
                          'sourceManifest',
                          'compatibilityRequirements'],
             'type': 'object'},
  'path': ['GenerationAdoptionRequestV1', 'oneOf', '2', 'properties', 'definition']},
 {'after': {'additionalProperties': False,
            'properties': {'definition': {'$ref': '#/$defs/ContentDefinition'},
                           'locale': {'$ref': '#/$defs/Locale'},
                           'worldSourceArchive': {'$ref': '#/$defs/WorldSourceArchiveInputV1'}},
            'required': ['definition', 'locale'],
            'type': 'object'},
  'before': {'additionalProperties': False,
             'properties': {'definition': {'$ref': '#/$defs/ContentDefinition'},
                            'locale': {'$ref': '#/$defs/Locale'}},
             'required': ['definition', 'locale'],
             'type': 'object'},
  'path': ['CreateContentPackageRequest']},
 {'after': {'oneOf': [{'$ref': '#/$defs/PrivatePlaytestCompilerPolicy'},
                      {'$ref': '#/$defs/PrivatePlaytestCompilerPolicyV2'},
                      {'$ref': '#/$defs/PrivatePlaytestCompilerPolicyV3'},
                      {'$ref': '#/$defs/PrivatePlaytestCompilerPolicyV4'},
                      {'$ref': '#/$defs/PrivatePlaytestCompilerPolicyV5'}],
            'x-dreamecho-policy': {'capabilityOmission': 'ClientCapabilities '
                                                         'supportedPrivatePlaytestPolicies omitted '
                                                         'means V1 only, never infer V2 from '
                                                         'interaction/choice/buildId.',
                                   'publicConsequenceV3': 'V3 requires explicit V3 capability and '
                                                          'exact request acknowledgement. Omitted '
                                                          'capabilities remain V1 only. '
                                                          'V1/V2/development cannot claim V3; no '
                                                          'inference from choice or buildId. '
                                                          'Accepted/original receipt semantics are '
                                                          'unchanged.',
                                   'requestAcknowledgement': 'QuoteAction and CreateTurnRequest '
                                                             'optional '
                                                             'privatePlaytestCompilerPolicy is '
                                                             'preserved in complete fingerprints. '
                                                             'V2 fresh requires explicit V2 '
                                                             'matching actual stored entry; '
                                                             'V1/development rejects V2 claim; '
                                                             'exact historical originals remain '
                                                             'first.'}},
  'before': {'oneOf': [{'$ref': '#/$defs/PrivatePlaytestCompilerPolicy'},
                       {'$ref': '#/$defs/PrivatePlaytestCompilerPolicyV2'},
                       {'$ref': '#/$defs/PrivatePlaytestCompilerPolicyV3'},
                       {'$ref': '#/$defs/PrivatePlaytestCompilerPolicyV4'}],
             'x-dreamecho-policy': {'capabilityOmission': 'ClientCapabilities '
                                                          'supportedPrivatePlaytestPolicies '
                                                          'omitted means V1 only, never infer V2 '
                                                          'from interaction/choice/buildId.',
                                    'publicConsequenceV3': 'V3 requires explicit V3 capability and '
                                                           'exact request acknowledgement. Omitted '
                                                           'capabilities remain V1 only. '
                                                           'V1/V2/development cannot claim V3; no '
                                                           'inference from choice or buildId. '
                                                           'Accepted/original receipt semantics '
                                                           'are unchanged.',
                                    'requestAcknowledgement': 'QuoteAction and CreateTurnRequest '
                                                              'optional '
                                                              'privatePlaytestCompilerPolicy is '
                                                              'preserved in complete fingerprints. '
                                                              'V2 fresh requires explicit V2 '
                                                              'matching actual stored entry; '
                                                              'V1/development rejects V2 claim; '
                                                              'exact historical originals remain '
                                                              'first.'}},
  'path': ['SupportedPrivatePlaytestCompilerPolicy']},
 {'after': {'oneOf': [{'$ref': '#/$defs/PublicPlaytestProjection'},
                      {'$ref': '#/$defs/PublicPlaytestProjectionV2'},
                      {'$ref': '#/$defs/PublicPlaytestProjectionV3'},
                      {'$ref': '#/$defs/PublicPlaytestProjectionV4'},
                      {'$ref': '#/$defs/PublicPlaytestProjectionV5'}]},
  'before': {'oneOf': [{'$ref': '#/$defs/PublicPlaytestProjection'},
                       {'$ref': '#/$defs/PublicPlaytestProjectionV2'},
                       {'$ref': '#/$defs/PublicPlaytestProjectionV3'},
                       {'$ref': '#/$defs/PublicPlaytestProjectionV4'}]},
  'path': ['SupportedPublicPlaytestProjection']},
 {'after': {'oneOf': [{'$ref': '#/$defs/PrivatePlaytestLimits'},
                      {'$ref': '#/$defs/PrivatePlaytestLimitsV4'},
                      {'$ref': '#/$defs/PrivatePlaytestLimitsV5'}],
            'x-dreamecho-policy': 'V4 metadata requires maxScenes2; V1/V2/V3 retain exact old '
                                  'maxScenes1. Other fixed limits and grant duration are '
                                  'unchanged. Core/SDK enforce the policy-to-limits binding.'},
  'before': {'oneOf': [{'$ref': '#/$defs/PrivatePlaytestLimits'},
                       {'$ref': '#/$defs/PrivatePlaytestLimitsV4'}],
             'x-dreamecho-policy': 'V4 metadata requires maxScenes2; V1/V2/V3 retain exact old '
                                   'maxScenes1. Other fixed limits and grant duration are '
                                   'unchanged. Core/SDK enforce the policy-to-limits binding.'},
  'path': ['SupportedPrivatePlaytestLimits']},
 {'after': 5,
  'before': 4,
  'path': ['ClientCapabilities', 'properties', 'supportedPrivatePlaytestPolicies', 'maxItems']}]
_MISSING = object()

def _digest(value):
    data = json.dumps(value, sort_keys=True, ensure_ascii=False, separators=(',', ':'), allow_nan=False).encode('utf-8')
    return hashlib.sha256(data).hexdigest()

def _parent(root, path):
    node = root
    try:
        for part in path[:-1]:
            node = node[int(part)] if isinstance(node, list) else node[part]
        return node, int(path[-1]) if isinstance(node, list) else path[-1]
    except (KeyError, IndexError, TypeError, ValueError):
        raise AssertionError('missing V5 slot ' + repr(path)) from None

def _get(root, path):
    parent, key = _parent(root, path)
    try:
        return parent[key]
    except (KeyError, IndexError, TypeError):
        return _MISSING

def _matches(actual, expected):
    return actual is not _MISSING and _digest(actual) == _digest(expected)

def restore_pre_world_editor_v5_definitions(definitions):
    """Reverse all frozen V5 definitions and slots, rejecting partial or changed layers."""
    present = set(DEFINITION_HASHES).intersection(definitions)
    before = all(_matches(_get(definitions, slot['path']), slot['before']) for slot in SLOTS)
    if not present and before:
        return copy.deepcopy(definitions)
    if present != set(DEFINITION_HASHES):
        raise AssertionError('partial or missing V5 definitions')
    for name, expected in DEFINITION_HASHES.items():
        if _digest(definitions[name]) != expected:
            raise AssertionError('unapproved V5 definition ' + name)
    for slot in SLOTS:
        if not _matches(_get(definitions, slot['path']), slot['after']):
            raise AssertionError('unapproved V5 slot ' + repr(slot['path']))
    result = copy.deepcopy(definitions)
    for slot in reversed(SLOTS):
        parent, key = _parent(result, slot['path'])
        parent[key] = copy.deepcopy(slot['before'])
    for name in DEFINITION_HASHES:
        del result[name]
    return result
