"""Closed V3 author declarations; old formats remain exact, no runtime authority."""
import copy, hashlib, json, unittest
from pathlib import Path
import rfc8785
from jsonschema import Draft202012Validator
from scripts.dreamecho_generate import render_types
from tests.contracts.character_profile_v4_inventory import restore_pre_character_profile_v4_definitions

ROOT=Path(__file__).resolve().parents[2]
def fixture(name):return json.loads((ROOT/'contracts/examples/accepted'/f'{name}.json').read_bytes())
def digest(value):return 'sha256:'+hashlib.sha256(rfc8785.dumps(value)).hexdigest()
NEW_DEFS={'CharacterAssetDefinitionV3','CharacterProfileV3','CharacterPortrayalV3','CharacterVoiceMediaV3',
          'CharacterMediaV3','CharacterImageCreationV3','CharacterCreationV3','CharacterStylePromptVariantV3'}

class CharacterCardV3Contracts(unittest.TestCase):
 def setUp(self):self.defs=restore_pre_character_profile_v4_definitions(json.loads((ROOT/'contracts/json-schema/dreamecho.schema.json').read_bytes())['$defs'])
 def validator(self,name='CharacterAssetDefinition'):
  self.assertTrue(name in self.defs,'missing '+name)
  return Draft202012Validator({'$ref':'#/$defs/'+name,'$defs':self.defs})
 def test_v1_v2_graph_and_raw_fixtures_remain_exact(self):
  reached=set()
  def walk(name):
   if name in reached:return
   reached.add(name)
   def visit(value):
    if isinstance(value,dict):
     if '$ref' in value:walk(value['$ref'].rsplit('/',1)[1])
     for v in value.values():visit(v)
    elif isinstance(value,list):
     for v in value:visit(v)
   visit(self.defs[name])
  walk('CharacterAssetDefinitionV1');walk('CharacterAssetDefinitionV2')
  self.assertEqual(len(reached),39)
  self.assertEqual(digest({n:self.defs[n] for n in sorted(reached)}),'sha256:933fc8eab8d5bc22614ae12fa125b4df59fa7fbbc5f29ae9b4b5bdbe0b516c62')
  for name,expected in {'CharacterAssetDefinition':'56e2bf6f854d5e649c4630f32ca23f7c5d70d92040ff20a6879de94e9a411256',
    'CharacterAssetDefinitionV2':'ad899d09b403ad349c94b2b85d0513e3b8c7d262824331f0f5954709d66f7329',
    'CharacterAssetDefinitionV2Minimal':'e895cae1bdfbb3191b118a3d0de548a9d7db56c6f3ec4c025963e3b4832d1596',
    'CharacterAssetWriteResultV2':'49c33a088be3e54007ff939f7f9b34543846bfd531e44f3fe611c643314740d2',
    'CreateCharacterAssetRequestV2':'4943909d6ed5da0d7f4127bc8762d8727faa96fce69e5fb93c25c28b41744ce0'}.items():
   self.assertEqual(hashlib.sha256((ROOT/'contracts/examples/accepted'/f'{name}.json').read_bytes()).hexdigest(),expected,name)
 def test_v3_has_eight_new_defs_and_is_a_third_closed_union_member(self):
  self.assertTrue(NEW_DEFS<=self.defs.keys())
  self.assertEqual(self.defs['CharacterAssetDefinition']['oneOf'],[{'$ref':'#/$defs/CharacterAssetDefinitionV1'},{'$ref':'#/$defs/CharacterAssetDefinitionV2'},{'$ref':'#/$defs/CharacterAssetDefinitionV3'}])
  for name in NEW_DEFS:
   self.assertIs(self.defs[name]['additionalProperties'],False,name)
   self.assertEqual(set(self.defs[name]['required']),set(self.defs[name]['properties']),name)
  for name in ('CharacterAssetDefinitionV3','CharacterAssetDefinitionV3Minimal'):
   self.assertTrue(self.validator().is_valid(fixture(name)),name)
 def test_v3_preserves_false_zero_null_empty_and_signed_int32_endpoints(self):
  valid=self.validator();full=fixture('CharacterAssetDefinitionV3')
  for value in (None,-2147483648,0,2147483647):
   card=copy.deepcopy(full);card['profile']['apparentAge']=value;self.assertTrue(valid.is_valid(card),value)
  for value in (-2147483649,2147483648,0.5,True,'0'):
   card=copy.deepcopy(full);card['profile']['apparentAge']=value;self.assertFalse(valid.is_valid(card),value)
  for value in (None,False,True):
   card=copy.deepcopy(full);card['profile']['isHuman']=value;self.assertTrue(valid.is_valid(card),value)
  for group,key in [('profile','occupationEnglish'),('portrayal','intimacyLevel'),('portrayal','relationshipMode'),('portrayal','narrativeMode')]:
   for value in (None,'',' \t\n','中文 👩‍🚀 e\u0301 é','😀'*20000):
    card=copy.deepcopy(full);card[group][key]=value;self.assertTrue(valid.is_valid(card),(group,key))
   for value in ('a\rb','x'*20001,False,42):
    card=copy.deepcopy(full);card[group][key]=value;self.assertFalse(valid.is_valid(card),(group,key))
 def test_independent_audition_key_survives_all_binding_kinds(self):
  full=fixture('CharacterAssetDefinitionV3');valid=self.validator()
  for binding in (None,full['media']['voice']['binding'],fixture('CharacterAssetDefinitionV2')['media']['voice']['binding']):
   for key in (None,'',' ','字'*256):
    card=copy.deepcopy(full);card['media']['voice'].update(binding=binding,auditionLanguageKey=key);self.assertTrue(valid.is_valid(card))
   for key in ('x'*257,'line\n',False,0):
    card=copy.deepcopy(full);card['media']['voice'].update(binding=binding,auditionLanguageKey=key);self.assertFalse(valid.is_valid(card))
 def test_variants_reuse_the_original_prompt_schema_and_declare_exact_key_uniqueness(self):
  self.validator('CharacterStylePromptVariantV3')
  self.assertEqual(self.defs['CharacterStylePromptVariantV3']['properties']['prompt'],self.defs['CharacterImageCreationV2']['properties']['prompt'])
  full=fixture('CharacterAssetDefinitionV3');valid=self.validator()
  full['creation']['image']['stylePromptVariants']=[{'styleKey':str(i),'prompt':''} for i in range(64)]
  self.assertTrue(valid.is_valid(full))
  full['creation']['image']['stylePromptVariants'].append({'styleKey':'extra','prompt':''});self.assertFalse(valid.is_valid(full))
  self.assertEqual(self.defs['CharacterImageCreationV3']['x-dreamecho-policy']['uniqueStyleKey'],'byte-exact, including empty and whitespace; no trim or Unicode normalization')
 def test_all_new_fields_are_required_only_in_v3_and_old_shapes_never_gain_defaults(self):
  self.validator('CharacterAssetDefinitionV3');valid=self.validator();full=fixture('CharacterAssetDefinitionV3')
  paths=[('profile',k) for k in ('apparentAge','isHuman','occupationEnglish')]+[('portrayal',k) for k in ('intimacyLevel','relationshipMode','narrativeMode')]
  for group,key in paths:
   card=copy.deepcopy(full);del card[group][key];self.assertFalse(valid.is_valid(card),(group,key))
  for old in ('CharacterAssetDefinition','CharacterAssetDefinitionV2'):
   self.assertTrue(valid.is_valid(fixture(old)))
  old=fixture('CharacterAssetDefinitionV2');old['profile']['apparentAge']=None;self.assertFalse(valid.is_valid(old))
 def test_v3_jcs_hash_and_original_proof_include_every_new_value(self):
  full=fixture('CharacterAssetDefinitionV3');proof=fixture('CharacterAssetWriteResultV3')
  self.assertTrue(self.validator('CharacterAssetWriteResult').is_valid(proof))
  self.assertEqual(digest(full),'sha256:15c1b25a2b69d69ff99b614b4cf131d1354eb71f0a30e6c210fc6c976df0dc16')
  self.assertEqual(proof['receipt']['metadata']['contentHash'],digest(full))
  self.assertEqual(digest({'kind':'dreamecho.content.character_asset.create.v1','request':{'definition':full}}),proof['receipt']['requestFingerprint'])
 def test_current_codegen_graph_preserves_v3(self):
  # self.defs is a historical V3 projection, not a closed current generation graph.
  # Later definitions retain V4 references; generate from the complete live schema.
  schema=json.loads((ROOT/'contracts/json-schema/dreamecho.schema.json').read_bytes())
  ts,_=render_types(schema)
  self.assertIn('CharacterAssetDefinitionV3',ts)

if __name__=='__main__':unittest.main()
