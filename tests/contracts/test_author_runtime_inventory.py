from tests.contracts.historical_stages import stage_document
"""AUTHOR-only additive compatibility and exact private endpoint declaration.

No runtime signature/consumption behavior is claimed by these contract checks.
"""
from tests.contracts.player_performance_turn_inventory import restore_pre_player_turn_definitions
from tests.contracts.logical_character_erasure_inventory import restore_pre_logical_character_erasure_definitions
from tests.contracts.generation_adoption_inventory import GENERATION_ADOPTION_DEFS, without_generation_adoption_definitions, without_generation_adoption_public_operations
import copy,hashlib,json,unittest
from pathlib import Path
import rfc8785
from tests.contracts.author_runtime_inventory import AUTHOR_RUNTIME_DEFS,AUTHOR_RUNTIME_PATH,without_author_runtime_definitions,assert_author_runtime_operation
from tests.contracts.runtime_text_inventory import RUNTIME_TEXT_DEFS,without_runtime_text_definitions
from tests.contracts.private_public_consequence_inventory import restore_pre_consequence_definitions
from tests.contracts.private_scene_transition_inventory import restore_pre_scene_transition_definitions
import tests.contracts.test_private_authored_choice as old_choice
import tests.contracts.test_private_public_consequence as old_consequence

ROOT=Path(__file__).resolve().parents[2]
PRE_AUTHOR_811_JCS='b387115f700db21f65cbc14da85c92e2c183b0718e2b9e67d6b30cce5828c0c8'
class AuthorRuntimeInventoryContracts(unittest.TestCase):
 @classmethod
 def setUpClass(cls):
  cls.defs=json.loads((ROOT/'contracts/json-schema/dreamecho.schema.json').read_bytes())['$defs']
  cls.api=json.loads((ROOT/'contracts/openapi/runtime.openapi.json').read_bytes())
 def assert_pre_author(self,definitions):
  before=without_author_runtime_definitions(restore_pre_scene_transition_definitions(without_generation_adoption_definitions(restore_pre_logical_character_erasure_definitions(definitions))))
  self.assertEqual(len(before),811)
  self.assertEqual(hashlib.sha256(rfc8785.dumps(before)).hexdigest(),PRE_AUTHOR_811_JCS)
 def test_only_exact_thirteen_author_additions_preserve_complete811_hash(self):
  historical_defs = restore_pre_player_turn_definitions(stage_document('856', 'schema')['$defs'])
  self.assertEqual(len(AUTHOR_RUNTIME_DEFS),13);self.assert_pre_author(historical_defs)
  pre_scene=restore_pre_scene_transition_definitions(without_generation_adoption_definitions(restore_pre_logical_character_erasure_definitions(historical_defs)))
  before=without_author_runtime_definitions(pre_scene)
  self.assertEqual(set(pre_scene)-set(before),AUTHOR_RUNTIME_DEFS)
  for name in before:self.assertEqual(before[name],pre_scene[name])
  missing=copy.deepcopy(historical_defs);del missing['AuthorRuntimeContextV1']
  with self.assertRaises(AssertionError):without_author_runtime_definitions(missing)
 def test_r05_only_inverse_keeps_author_and_text_types_without_hiding_them(self):
  historical_defs = restore_pre_player_turn_definitions(stage_document('856', 'schema')['$defs'])
  original=copy.deepcopy(historical_defs);pre_r05=restore_pre_consequence_definitions(restore_pre_scene_transition_definitions(without_generation_adoption_definitions(restore_pre_logical_character_erasure_definitions(historical_defs))))
  self.assertEqual(len(pre_r05),818)
  for name in AUTHOR_RUNTIME_DEFS|RUNTIME_TEXT_DEFS:self.assertEqual(pre_r05[name],historical_defs[name])
  older=without_author_runtime_definitions(pre_r05);self.assertEqual(len(older),805)
  before_runtime=without_runtime_text_definitions(older)
  self.assertEqual(len(before_runtime),796)
  self.assertEqual(hashlib.sha256(rfc8785.dumps(before_runtime)).hexdigest(),old_consequence.BASE_DEFS_HASH)
  self.assertEqual(historical_defs,original)
 def test_eight_unapproved_mutants_fail_author811_and_both_old_golden_views(self):
  mutations=(
   ('counter',lambda d:d['Counter'].__setitem__('maximum',9007199254740990)),
   ('intent',lambda d:d['PlayerIntent']['oneOf'].reverse()),
   ('scene',lambda d:d['ContentScene']['properties']['title'].__setitem__('maxLength',257)),
   ('quote',lambda d:d['QuoteAction'].__setitem__('additionalProperties',True)),
   ('caps',lambda d:d['ClientCapabilities']['properties'].__setitem__('protocolVersion',{'type':'integer'})),
   ('world_runtime',lambda d:d['RuntimeExecutionResult']['oneOf'].reverse()),
   ('prefix_not_allowlisted',lambda d:d.__setitem__('AuthorRuntimeUnapprovedExtensionV1',{'type':'string'})),
   ('old_policy_literal',lambda d:d['PrivatePlaytestCompilerPolicy'].__setitem__('const','unapproved')),
  )
  for name,mutate in mutations:
   original=stage_document('856', 'schema')['$defs'];changed=copy.deepcopy(original);mutate(changed);self.assertNotEqual(changed,original)
   with self.subTest(mutant=name,baseline=811):
    with self.assertRaises(AssertionError):self.assert_pre_author(restore_pre_player_turn_definitions(changed))
   for cls,method in ((old_choice.PrivateAuthoredChoiceContracts,'test_only_approved_old_leaf_changes_and_new_definitions'),(old_consequence.PrivatePublicConsequenceContracts,'test_exact_inverse_restores_all796_definitions')):
    with self.subTest(mutant=name,baseline=cls.__name__):
     case=cls(method)
     with self.assertRaises(AssertionError):case.assert_historical_definitions(changed)
 def test_author_internal_operation_is_body_hmac_one_shot_contract_not_world_header(self):
  op=self.api['paths'][AUTHOR_RUNTIME_PATH]['post']
  assert_author_runtime_operation(self,'runtime',AUTHOR_RUNTIME_PATH,'post',op,self.defs)
  for name,mutate in (
   ('world_header',lambda x:x.__setitem__('parameters',[{'name':'X-DreamEcho-Capability'}])),
   ('idempotency_header',lambda x:x.__setitem__('parameters',[{'name':'Idempotency-Key'}])),
   ('world_request',lambda x:x['requestBody']['content']['application/json']['schema'].__setitem__('$ref','../json-schema/dreamecho.schema.json#/$defs/RuntimeExecutionRequest')),
   ('world_security',lambda x:x['security'][0].__setitem__('runCapability',[])),
   ('default_cli',lambda x:x['x-dreamecho-policy'].__setitem__('defaultCLIEnabled',True)),
   ('production',lambda x:x['x-dreamecho-policy'].__setitem__('D0ProductionReadiness',True)),
   ('public',lambda x:x['x-dreamecho-policy'].__setitem__('publicRoute',True)),
   ('wrong_result_protocol',lambda x:x['responses']['200']['headers']['X-DreamEcho-Runtime-Result']['schema'].__setitem__('const','text-observation-v1')),
  ):
   with self.subTest(mutant=name):
    changed=copy.deepcopy(op);mutate(changed)
    with self.assertRaises(AssertionError):assert_author_runtime_operation(self,'runtime',AUTHOR_RUNTIME_PATH,'post',changed,self.defs)
