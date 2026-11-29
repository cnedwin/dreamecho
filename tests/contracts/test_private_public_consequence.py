from tests.contracts.historical_stages import stage_document
"""Actual structural contract validation; semantic bindings are Content/World rules."""
from tests.contracts.player_performance_turn_inventory import restore_pre_player_turn_definitions
from tests.contracts.logical_character_erasure_inventory import restore_pre_logical_character_erasure_definitions
from tests.contracts.generation_adoption_inventory import GENERATION_ADOPTION_DEFS, without_generation_adoption_definitions, without_generation_adoption_public_operations
import copy,hashlib,json,unittest
from pathlib import Path
import rfc8785
from jsonschema import Draft202012Validator

ROOT=Path(__file__).resolve().parents[2]
POLICY='dreamecho.private_playtest.public_projection.v3'
BASE_DEFS_HASH='f5e405aa90865a7d34a9fb0ec41512d8feb77f7b5500fb48bbbc798ef431a144'
NEW_DEFS={'ContentChoiceConsequenceOptionV1','ContentChoiceConsequencesV1','PrivatePlaytestCompilerPolicyV3','PublicPlaytestSceneV3','PublicPlaytestProjectionV3','PrivatePlaytestPublicChoiceStateV1'}
def consequence():
 return {'schemaVersion':'1','decisionPointId':'de_decisionpoint_'+'0'*26,'characterId':'de_character_'+'0'*26,'metric':'trust','initialValue':50,'minimum':0,'maximum':100,'optionEffects':[{'optionId':'de_option_'+'0'*26,'delta':5},{'optionId':'de_option_'+'1'*26,'delta':-10}]}

class PrivatePublicConsequenceContracts(unittest.TestCase):
 @classmethod
 def setUpClass(cls):cls.schema=json.loads((ROOT/'contracts/json-schema/dreamecho.schema.json').read_bytes());cls.defs=cls.schema['$defs']
 def valid(self,n,v):
  self.assertTrue(n in self.defs,'missing definition '+n)
  return Draft202012Validator({'$ref':'#/$defs/'+n,'$defs':self.defs}).is_valid(v)
 def test_public_consequence_is_closed_bounded_and_not_an_option_extension(self):
  self.assertTrue(self.valid('ContentChoiceConsequencesV1',consequence()))
  for d in (-10,0,10):
   x=consequence();x['optionEffects'][0]['delta']=d;self.assertTrue(self.valid('ContentChoiceConsequencesV1',x))
  for field,value in [('schemaVersion',1),('metric','affinity'),('initialValue',49),('minimum',-1),('maximum',101),('prompt','secret'),('expression','x+1'),('authority',True),('characterId',None)]:
   x=consequence();x[field]=value;self.assertFalse(self.valid('ContentChoiceConsequencesV1',x),(field,value))
  for d in (-11,11,0.5,True,'5',None):
   x=consequence();x['optionEffects'][0]['delta']=d;self.assertFalse(self.valid('ContentChoiceConsequencesV1',x),d)
  for size in (0,1,5):
   x=consequence();x['optionEffects']=[x['optionEffects'][0]]*size;self.assertFalse(self.valid('ContentChoiceConsequencesV1',x))
  self.assertFalse(self.valid('ContentChoiceOptionV1',{'optionId':'de_option_'+'0'*26,'label':'same','effect':consequence()}))
 def test_optional_sibling_and_explicit_policy_preserve_legacy_omission(self):
  scene={'sceneId':'de_scene_'+'0'*26,'title':'unchanged','characterIds':[],'decisionPoints':[]}
  self.assertTrue(self.valid('ContentScene',scene))
  self.assertTrue(self.valid('ContentScene',{**scene,'authoredChoiceConsequences':[]}))
  self.assertTrue(self.valid('ContentScene',{**scene,'authoredChoiceConsequences':[consequence()]}))
  self.assertFalse(self.valid('ContentScene',{**scene,'authoredChoiceConsequences':None}))
  self.assertNotEqual(rfc8785.dumps(scene),rfc8785.dumps({**scene,'authoredChoiceConsequences':[]}))
  cap=json.loads((ROOT/'contracts/examples/accepted/ClientCapabilities.json').read_bytes())
  policies=['dreamecho.private_playtest.public_projection.v1','dreamecho.private_playtest.public_projection.v2',POLICY]
  self.assertTrue(self.valid('ClientCapabilities',{**cap,'supportedPrivatePlaytestPolicies':policies}))
  self.assertTrue(self.valid('SupportedPrivatePlaytestCompilerPolicy',POLICY))
  self.assertFalse(self.valid('PrivatePlaytestCompilerPolicyV2',POLICY))
 def test_v3_projection_is_disjoint_and_keeps_old_compatibility_shape(self):
  p=json.loads((ROOT/'contracts/examples/accepted/PublicPlaytestProjectionV2.json').read_bytes())
  p['schemaVersion']='3';p['compilerPolicy']=POLICY;p['scene']['authoredChoiceConsequences']=[consequence()]
  self.assertTrue(self.valid('PublicPlaytestProjectionV3',p))
  self.assertTrue(self.valid('SupportedPublicPlaytestProjection',p))
  self.assertFalse(self.valid('PublicPlaytestProjectionV2',p))
  for field,value in [('schemaVersion','2'),('compilerPolicy','dreamecho.private_playtest.public_projection.v2')]:
   x=copy.deepcopy(p);x[field]=value;self.assertFalse(self.valid('PublicPlaytestProjectionV3',x))
  x=copy.deepcopy(p);x['scene']['authoredChoiceConsequences']=[];self.assertFalse(self.valid('PublicPlaytestProjectionV3',x))
 def test_exact_inverse_restores_all796_definitions(self):
  self.assert_historical_definitions(stage_document('856', 'schema')['$defs'])
 def assert_historical_definitions(self, definitions):
  historical_defs = restore_pre_player_turn_definitions(definitions)
  from tests.contracts.private_public_consequence_inventory import restore_pre_consequence_definitions
  from tests.contracts.runtime_text_inventory import without_runtime_text_definitions
  from tests.contracts.author_runtime_inventory import without_author_runtime_definitions
  from tests.contracts.private_scene_transition_inventory import restore_pre_scene_transition_definitions
  before_runtime=without_author_runtime_definitions(without_runtime_text_definitions(restore_pre_scene_transition_definitions(without_generation_adoption_definitions(restore_pre_logical_character_erasure_definitions(historical_defs)))))
  old=restore_pre_consequence_definitions(before_runtime)
  self.assertEqual(len(old),796)
  self.assertEqual(set(before_runtime)-set(old),NEW_DEFS)
  self.assertEqual(hashlib.sha256(rfc8785.dumps(old)).hexdigest(),BASE_DEFS_HASH)
