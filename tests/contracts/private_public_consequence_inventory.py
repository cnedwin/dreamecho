"""Exact inverse of the approved R05 additions, for historical inventory checks only."""
import copy
NEW_DEFS={'ContentChoiceConsequenceOptionV1','ContentChoiceConsequencesV1','PrivatePlaytestCompilerPolicyV3','PublicPlaytestSceneV3','PublicPlaytestProjectionV3','PrivatePlaytestPublicChoiceStateV1'}
def restore_pre_consequence_definitions(definitions):
 r=copy.deepcopy(definitions)
 for n in NEW_DEFS:r.pop(n,None)
 props=r['ContentScene']['properties'];field='authoredChoiceConsequences'
 if field in props:
  expected={'type':'array','items':{'$ref':'#/$defs/ContentChoiceConsequencesV1'},'minItems':0,'maxItems':1}
  if props[field]!=expected or field in r['ContentScene']['required']:raise AssertionError('unapproved public consequence slot')
  del props[field]
 cap=r['ClientCapabilities']['properties'].get('supportedPrivatePlaytestPolicies')
 if cap is not None:
  if cap['maxItems'] not in (2,3):raise AssertionError('unapproved supported policy bound')
  cap['maxItems']=2
 for name,target in [('SupportedPrivatePlaytestCompilerPolicy','PrivatePlaytestCompilerPolicyV3'),('SupportedPublicPlaytestProjection','PublicPlaytestProjectionV3')]:
  if name in r:
   refs=r[name]['oneOf'];needle={'$ref':'#/$defs/'+target}
   if needle in refs:
    if refs[-1]!=needle or refs.count(needle)!=1:raise AssertionError('unapproved V3 union')
    refs.pop()
 policy=r.get('SupportedPrivatePlaytestCompilerPolicy',{}).get('x-dreamecho-policy',{})
 if 'publicConsequenceV3' in policy:
  if policy['publicConsequenceV3']!='V3 requires explicit V3 capability and exact request acknowledgement. Omitted capabilities remain V1 only. V1/V2/development cannot claim V3; no inference from choice or buildId. Accepted/original receipt semantics are unchanged.':raise AssertionError('unapproved V3 policy')
  del policy['publicConsequenceV3']
 mapping=r['PrivatePlaytestDescriptorAvailable']['properties']['compatibilityRequirements'].get('x-dreamecho-policy',{}).get('requirementsByCompilerPolicy',{})
 if 'dreamecho.private_playtest.public_projection.v3' in mapping:
  if mapping['dreamecho.private_playtest.public_projection.v3']!='#/$defs/PrivatePlaytestCompatibilityRequirementsV2':raise AssertionError('unapproved V3 descriptor')
  del mapping['dreamecho.private_playtest.public_projection.v3']
 state=r['PrivatePlaytestEntryAvailable']['properties']
 if 'publicChoiceState' in state:
  if state['publicChoiceState']!={'$ref':'#/$defs/PrivatePlaytestPublicChoiceStateV1'} or 'publicChoiceState' in r['PrivatePlaytestEntryAvailable']['required']:raise AssertionError('unapproved public current state')
  del state['publicChoiceState']
 return r
