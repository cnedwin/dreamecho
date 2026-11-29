"""Exact V4-only inverse for historical inventory checks; never an authority check."""
import copy
NEW_DEFS=frozenset(['ContentChoiceSceneTargetV1', 'ContentChoiceSceneTransitionsV1', 'PrivatePlaytestCompilerPolicyV4', 'PrivatePlaytestLimitsV4', 'PrivatePlaytestPublicSceneStateV1', 'PublicPlaytestEntrySceneV4', 'PublicPlaytestProjectionV4', 'SupportedPrivatePlaytestLimits'])
SLOTS=[{'path': ['ContentDefinition', 'properties', 'entrySceneId'], 'oldPresent': False, 'old': None, 'new': {'$ref': '#/$defs/SceneId'}}, {'path': ['ContentScene', 'properties', 'authoredSceneTransitions'], 'oldPresent': False, 'old': None, 'new': {'type': 'array', 'items': {'$ref': '#/$defs/ContentChoiceSceneTransitionsV1'}, 'minItems': 0, 'maxItems': 1}}, {'path': ['ClientCapabilities', 'properties', 'supportedPrivatePlaytestPolicies', 'maxItems'], 'oldPresent': True, 'old': 3, 'new': 4}, {'path': ['SupportedPrivatePlaytestCompilerPolicy', 'oneOf'], 'oldPresent': True, 'old': [{'$ref': '#/$defs/PrivatePlaytestCompilerPolicy'}, {'$ref': '#/$defs/PrivatePlaytestCompilerPolicyV2'}, {'$ref': '#/$defs/PrivatePlaytestCompilerPolicyV3'}], 'new': [{'$ref': '#/$defs/PrivatePlaytestCompilerPolicy'}, {'$ref': '#/$defs/PrivatePlaytestCompilerPolicyV2'}, {'$ref': '#/$defs/PrivatePlaytestCompilerPolicyV3'}, {'$ref': '#/$defs/PrivatePlaytestCompilerPolicyV4'}]}, {'path': ['SupportedPublicPlaytestProjection', 'oneOf'], 'oldPresent': True, 'old': [{'$ref': '#/$defs/PublicPlaytestProjection'}, {'$ref': '#/$defs/PublicPlaytestProjectionV2'}, {'$ref': '#/$defs/PublicPlaytestProjectionV3'}], 'new': [{'$ref': '#/$defs/PublicPlaytestProjection'}, {'$ref': '#/$defs/PublicPlaytestProjectionV2'}, {'$ref': '#/$defs/PublicPlaytestProjectionV3'}, {'$ref': '#/$defs/PublicPlaytestProjectionV4'}]}, {'path': ['PrivatePlaytestDescriptorAvailable', 'properties', 'compatibilityRequirements', 'x-dreamecho-policy', 'requirementsByCompilerPolicy', 'dreamecho.private_playtest.public_projection.v4'], 'oldPresent': False, 'old': None, 'new': '#/$defs/PrivatePlaytestCompatibilityRequirementsV2'}, {'path': ['PrivatePlaytestGrantMetadata', 'properties', 'limits'], 'oldPresent': True, 'old': {'$ref': '#/$defs/PrivatePlaytestLimits'}, 'new': {'$ref': '#/$defs/SupportedPrivatePlaytestLimits'}}, {'path': ['PrivatePlaytestEntryAvailable', 'properties', 'publicSceneState'], 'oldPresent': False, 'old': None, 'new': {'$ref': '#/$defs/PrivatePlaytestPublicSceneStateV1'}}]
def restore_pre_scene_transition_definitions(definitions):
 result=copy.deepcopy(definitions)
 for name in NEW_DEFS:result.pop(name,None)
 for slot in reversed(SLOTS):
  node=result
  for key in slot['path'][:-1]:node=node[key]
  key=slot['path'][-1]
  if node.get(key)!=slot['new']:raise AssertionError('unapproved scene transition slot '+repr(slot['path']))
  if slot['oldPresent']:node[key]=copy.deepcopy(slot['old'])
  else:del node[key]
 return result
