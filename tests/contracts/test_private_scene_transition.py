from tests.contracts.historical_stages import stage_document
"""Structural two-scene contracts; runtime source and TxB binding are Core-owned."""
from tests.contracts.player_performance_turn_inventory import restore_pre_player_turn_definitions
from tests.contracts.logical_character_erasure_inventory import restore_pre_logical_character_erasure_definitions
from tests.contracts.generation_adoption_inventory import GENERATION_ADOPTION_DEFS, without_generation_adoption_definitions, without_generation_adoption_public_operations
import copy,json,hashlib,unittest
from pathlib import Path
import rfc8785
from jsonschema import Draft202012Validator
ROOT=Path(__file__).resolve().parents[2]
POLICY='dreamecho.private_playtest.public_projection.v4'
NEW_DEFS={'ContentChoiceSceneTargetV1','ContentChoiceSceneTransitionsV1','PrivatePlaytestCompilerPolicyV4','PublicPlaytestEntrySceneV4','PublicPlaytestProjectionV4','PrivatePlaytestPublicSceneStateV1','PrivatePlaytestLimitsV4','SupportedPrivatePlaytestLimits'}
def transition():
 return {'schemaVersion':'1','decisionPointId':'de_decisionpoint_'+'0'*26,'optionTargets':[{'optionId':'de_option_'+'0'*26,'targetSceneId':'de_scene_'+'1'*26},{'optionId':'de_option_'+'1'*26,'targetSceneId':'de_scene_'+'1'*26}]}
class PrivateSceneTransitionContracts(unittest.TestCase):
 @classmethod
 def setUpClass(cls):cls.defs=json.loads((ROOT/'contracts/json-schema/dreamecho.schema.json').read_bytes())['$defs']
 def valid(self,n,v):
  if n not in self.defs:return False
  return Draft202012Validator({'$ref':'#/$defs/'+n,'$defs':self.defs}).is_valid(v)
 def test_transition_is_a_closed_optional_sibling_and_preserves_option_v1(self):
  self.assertTrue(self.valid('ContentChoiceSceneTransitionsV1',transition()))
  for key,val in [('schemaVersion',1),('decisionPointId',None),('prompt','not a rule'),('effects',[])]:
   v=transition();v[key]=val;self.assertFalse(self.valid('ContentChoiceSceneTransitionsV1',v))
  for size in (0,1,5):
   v=transition();v['optionTargets']=[v['optionTargets'][0]]*size;self.assertFalse(self.valid('ContentChoiceSceneTransitionsV1',v))
  for key,val in [('targetSceneId',None),('targetSceneId','de_character_'+'1'*26),('intent',{'type':'say','text':'unsafe'})]:
   v=transition();v['optionTargets'][0][key]=val;self.assertFalse(self.valid('ContentChoiceSceneTransitionsV1',v))
  scene={'sceneId':'de_scene_'+'0'*26,'title':'entry','characterIds':[],'decisionPoints':[]}
  self.assertTrue(self.valid('ContentScene',scene))
  self.assertTrue(self.valid('ContentScene',{**scene,'authoredSceneTransitions':[]}))
  self.assertTrue(self.valid('ContentScene',{**scene,'authoredSceneTransitions':[transition()]}))
  self.assertFalse(self.valid('ContentScene',{**scene,'authoredSceneTransitions':None}))
  self.assertNotEqual(rfc8785.dumps(scene),rfc8785.dumps({**scene,'authoredSceneTransitions':[]}))
  self.assertFalse(self.valid('ContentChoiceOptionV1',{'optionId':'de_option_'+'0'*26,'label':'keep old closed shape','targetSceneId':'de_scene_'+'1'*26}))
 def test_v4_projection_keeps_old_unions_disjoint(self):
  p=json.loads((ROOT/'contracts/examples/accepted/PublicPlaytestProjectionV3.json').read_bytes())
  p.update(schemaVersion='4',compilerPolicy=POLICY,nextScene={'kind':'conditional_preview','sceneId':'de_scene_'+'1'*26,'title':'The public garden'})
  p['scene']['authoredSceneTransitions']=[transition()]
  self.assertTrue(self.valid('PublicPlaytestProjectionV4',p))
  self.assertTrue(self.valid('SupportedPublicPlaytestProjection',p))
  self.assertFalse(self.valid('PublicPlaytestProjectionV3',p))
  for key,val in [('schemaVersion','3'),('compilerPolicy','dreamecho.private_playtest.public_projection.v3'),('privateScene',{})]:
   v=copy.deepcopy(p);v[key]=val;self.assertFalse(self.valid('PublicPlaytestProjectionV4',v))
  v=copy.deepcopy(p);v['scene']['authoredSceneTransitions']=[];self.assertFalse(self.valid('PublicPlaytestProjectionV4',v))
 def test_v4_limits_and_current_scene_state_are_explicit_and_bounded(self):
  cap=json.loads((ROOT/'contracts/examples/accepted/ClientCapabilities.json').read_bytes())
  cap['supportedPrivatePlaytestPolicies']=['dreamecho.private_playtest.public_projection.v'+str(n)for n in range(1,5)]
  self.assertTrue(self.valid('ClientCapabilities',cap))
  self.assertFalse(self.valid('PrivatePlaytestCompilerPolicyV3',POLICY))
  limits=json.loads((ROOT/'contracts/examples/accepted/PrivatePlaytestLimits.json').read_bytes());limits['maxScenes']=2
  self.assertTrue(self.valid('PrivatePlaytestLimitsV4',limits));self.assertTrue(self.valid('SupportedPrivatePlaytestLimits',limits));self.assertFalse(self.valid('PrivatePlaytestLimits',limits))
  state={'sceneId':'de_scene_'+'1'*26,'title':'The public garden','presentationSceneId':'de_scene_'+'0'*26,'worldRevision':2}
  self.assertTrue(self.valid('PrivatePlaytestPublicSceneStateV1',state))
  for key,val in [('sceneId','de_character_'+'1'*26),('worldRevision',True),('worldRevision',-1),('worldRevision',9007199254740992),('hidden',True)]:
   self.assertFalse(self.valid('PrivatePlaytestPublicSceneStateV1',{**state,key:val}))

 def test_exact_inverse_preserves_the_complete802_definition_baseline(self):
  historical_defs = restore_pre_player_turn_definitions(stage_document('856', 'schema')['$defs'])
  from tests.contracts.private_scene_transition_inventory import restore_pre_scene_transition_definitions
  from tests.contracts.runtime_text_inventory import without_runtime_text_definitions
  from tests.contracts.author_runtime_inventory import without_author_runtime_definitions
  authoring_only=without_author_runtime_definitions(without_runtime_text_definitions(without_generation_adoption_definitions(restore_pre_logical_character_erasure_definitions(historical_defs))))
  old=restore_pre_scene_transition_definitions(authoring_only)
  self.assertEqual(len(old),802)
  self.assertEqual(set(authoring_only)-set(old),NEW_DEFS)
  self.assertEqual(hashlib.sha256(rfc8785.dumps(old)).hexdigest(),'527814039c8ba3fa7faf45b98c64db673d934f037f2e2f209f51ad78c5c3ab17')

 def test_every_new_definition_has_actual_corpus_and_missing_fields_are_rejected(self):
  index=json.loads((ROOT/'contracts/examples/index.json').read_bytes())
  rows=[r for r in index['cases']if r['schema'].split('/')[-1]in NEW_DEFS]
  self.assertEqual({r['schema'].split('/')[-1]for r in rows if r['valid']},NEW_DEFS)
  self.assertGreaterEqual(sum(not r['valid']for r in rows),30)
  for r in rows:
   self.assertEqual(self.valid(r['schema'].split('/')[-1],json.loads((ROOT/'contracts/examples'/r['file']).read_bytes())),r['valid'],r['file'])

 def test_exact_inverse_rejects_eight_unauthorized_old_slot_mutants(self):
  from tests.contracts.private_scene_transition_inventory import restore_pre_scene_transition_definitions,SLOTS
  for slot in SLOTS:
   d=copy.deepcopy(self.defs);node=d
   for key in slot['path'][:-1]:node=node[key]
   node[slot['path'][-1]]={'unapproved':True}
   with self.subTest(path=slot['path']),self.assertRaises(AssertionError):restore_pre_scene_transition_definitions(d)

 def test_exact_v4_inverse_preserves_all824_main_definitions_and_runtime_additions(self):
  historical_defs = restore_pre_player_turn_definitions(stage_document('856', 'schema')['$defs'])
  from tests.contracts.private_scene_transition_inventory import restore_pre_scene_transition_definitions
  from tests.contracts.runtime_text_inventory import RUNTIME_TEXT_DEFS
  from tests.contracts.author_runtime_inventory import AUTHOR_RUNTIME_DEFS
  original=copy.deepcopy(historical_defs);before=restore_pre_scene_transition_definitions(without_generation_adoption_definitions(restore_pre_logical_character_erasure_definitions(historical_defs)))
  self.assertEqual(len(before),824)
  self.assertEqual(hashlib.sha256(rfc8785.dumps(before)).hexdigest(),'6c498a78d96ada50c09fb52128b092f7f8bde2a50825391ad6e5662fc8a0033b')
  self.assertEqual(set(without_generation_adoption_definitions(restore_pre_logical_character_erasure_definitions(historical_defs)))-set(before),NEW_DEFS)
  for name in RUNTIME_TEXT_DEFS|AUTHOR_RUNTIME_DEFS:self.assertEqual(before[name],historical_defs[name])
  self.assertEqual(historical_defs,original)

 def test_unapproved_mutants_fail_all824_811_788_796_golden_views(self):
  from tests.contracts.private_scene_transition_inventory import restore_pre_scene_transition_definitions
  from tests.contracts.author_runtime_inventory import without_author_runtime_definitions
  from tests.contracts.test_private_authored_choice import PrivateAuthoredChoiceContracts
  from tests.contracts.test_private_public_consequence import PrivatePublicConsequenceContracts
  for name,mutate in (
   ('counter',lambda d:d['Counter'].__setitem__('maximum',9007199254740990)),
   ('intent',lambda d:d['PlayerIntent']['oneOf'].reverse()),
   ('scene',lambda d:d['ContentScene']['properties']['title'].__setitem__('maxLength',257)),
   ('quote',lambda d:d['QuoteAction'].__setitem__('additionalProperties',True)),
   ('caps',lambda d:d['ClientCapabilities']['properties'].__setitem__('protocolVersion',{'type':'integer'})),
   ('runtime',lambda d:d['RuntimeExecutionResult']['oneOf'].reverse()),
   ('unapproved_prefix',lambda d:d.__setitem__('PrivateSceneUnapprovedExtensionV1',{'type':'string'})),
   ('policy',lambda d:d['PrivatePlaytestCompilerPolicy'].__setitem__('const','unapproved')),
  ):
   changed=stage_document('856', 'schema')['$defs'];mutate(changed)
   restored=restore_pre_scene_transition_definitions(without_generation_adoption_definitions(restore_pre_logical_character_erasure_definitions(restore_pre_player_turn_definitions(changed))))
   self.assertNotEqual(hashlib.sha256(rfc8785.dumps(restored)).hexdigest(),'6c498a78d96ada50c09fb52128b092f7f8bde2a50825391ad6e5662fc8a0033b')
   self.assertNotEqual(hashlib.sha256(rfc8785.dumps(without_author_runtime_definitions(restored))).hexdigest(),'b387115f700db21f65cbc14da85c92e2c183b0718e2b9e67d6b30cce5828c0c8')
   for cls,method in ((PrivateAuthoredChoiceContracts,'test_only_approved_old_leaf_changes_and_new_definitions'),(PrivatePublicConsequenceContracts,'test_exact_inverse_restores_all796_definitions')):
    with self.subTest(mutant=name,baseline=cls.__name__):
     case=cls(method)
     with self.assertRaises(AssertionError):case.assert_historical_definitions(changed)
