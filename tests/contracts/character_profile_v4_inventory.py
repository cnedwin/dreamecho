"""Exact historical view of the three JTGO-profile capacity additions, never a runtime decoder."""
from copy import deepcopy
import hashlib
import rfc8785
from tests.contracts.character_knowledge_v5_inventory import restore_pre_character_knowledge_v5_definitions, restore_pre_character_knowledge_v5_examples

PROFILE_V4_DIGESTS={
 'CharacterProfileTagV4':'b1c43e5f8a78ec816e90eccf5d5ebb8254de97e8e11a5754d68a6075534637a4',
 'CharacterProfileV4':'1aae2742cc1c9b66e4a22bce62c4c73771c27f6088907f7af8580103adb35458',
 'CharacterAssetDefinitionV4':'e8bf91ee930fbe5a271c9aa63834e76216d60dd02bb7967a7172cdda52bc5703',
}
PROFILE_V4_EXAMPLES=tuple(
 {'name':('valid_' if valid else 'invalid_')+name,'schema':'#/$defs/'+schema,'file':('accepted/' if valid else 'rejected/')+name+'.json','valid':valid}
 for name,schema,valid in [
  ('CharacterProfileTagV4','CharacterProfileTagV4',True),('CharacterProfileV4','CharacterProfileV4',True),('CharacterAssetDefinitionV4','CharacterAssetDefinitionV4',True),
  ('CharacterProfileTagV4TooLong','CharacterProfileTagV4',False),('CharacterProfileV4AgeOverflow','CharacterProfileV4',False),('CharacterAssetDefinitionV4Unknown','CharacterAssetDefinitionV4',False),
 ])
def restore_pre_character_profile_v4_definitions(definitions):
 result=restore_pre_character_knowledge_v5_definitions(definitions)
 present=set(PROFILE_V4_DIGESTS)&result.keys()
 if not present:return result
 if present!=set(PROFILE_V4_DIGESTS):raise AssertionError('partial character profile V4 inventory')
 for name,digest in PROFILE_V4_DIGESTS.items():
  if hashlib.sha256(rfc8785.dumps(result[name])).hexdigest()!=digest:raise AssertionError('edited character profile V4 definition: '+name)
 expected=[{'$ref':'#/$defs/CharacterAssetDefinitionV'+str(n)} for n in (1,2,3,4)]
 if result['CharacterAssetDefinition']['oneOf']!=expected:raise AssertionError('edited character definition union')
 result['CharacterAssetDefinition']['oneOf'].pop()
 branches=result['GenerationAdoptionRequestV1']['oneOf'][0]['properties']['definition']['oneOf']
 expected_adoption=deepcopy(result['CharacterAssetDefinitionV4'])
 expected_adoption['properties']['publicDescription']=deepcopy(result['CharacterAssetPublicDescription'])
 expected_adoption['properties']['publicDescription']['minLength']=0
 if len(branches)!=4 or branches[-1]!=expected_adoption:raise AssertionError('edited V4 adoption branch')
 branches.pop()
 for name in PROFILE_V4_DIGESTS:del result[name]
 return result
def restore_pre_character_profile_v4_examples(cases):
 cases=restore_pre_character_knowledge_v5_examples(cases)
 v5_examples=(
  {'name':'valid_CharacterAssetDefinitionV5Knowledge200','schema':'#/$defs/CharacterAssetDefinitionV5','file':'accepted/CharacterAssetDefinitionV5Knowledge200.json','valid':True},
  {'name':'invalid_CharacterAssetDefinitionV5Knowledge201','schema':'#/$defs/CharacterAssetDefinitionV5','file':'rejected/CharacterAssetDefinitionV5Knowledge201.json','valid':False},
  {'name':'invalid_CharacterAssetDefinitionV4Knowledge65','schema':'#/$defs/CharacterAssetDefinitionV4','file':'rejected/CharacterAssetDefinitionV4Knowledge65.json','valid':False},
 )
 v5_names={case['name'] for case in v5_examples};selected_v5=[case for case in cases if case.get('name') in v5_names]
 if selected_v5 and (len(selected_v5)!=len(v5_examples) or any(selected_v5.count(case)!=1 for case in v5_examples)):raise AssertionError('partial/edited V5 knowledge example inventory')
 cases=[case for case in cases if case.get('name') not in v5_names]
 names={case['name']for case in PROFILE_V4_EXAMPLES};selected=[case for case in cases if case.get('name')in names]
 if selected and (len(selected)!=len(PROFILE_V4_EXAMPLES)or any(selected.count(case)!=1 for case in PROFILE_V4_EXAMPLES)):raise AssertionError('partial/edited V4 example inventory')
 return [case for case in cases if case.get('name')not in names]
