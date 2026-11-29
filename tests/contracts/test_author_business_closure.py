"""Private AUTHOR business closure is independent of supplier execution finality."""
from tests.contracts.historical_stages import stage_document
from copy import deepcopy
import hashlib,json,unittest
from pathlib import Path
from jsonschema import Draft202012Validator
import rfc8785
from scripts.dreamecho_generate import render_types
from tests.contracts.author_business_closure_inventory import restore_pre_author_business_closure_definitions
from tests.contracts.player_text_budget_inventory import restore_pre_player_text_budget_definitions
ROOT=Path(__file__).resolve().parents[2]
NAMES={"AuthorRuntimeBusinessUserCauseV1","AuthorRuntimeBusinessSourceCauseV1","AuthorRuntimeBusinessDeadlineCauseV1","AuthorRuntimeBusinessCauseV1","AuthorRuntimeBusinessDispatchClaimV1","AuthorRuntimeBusinessTaskClaimV1","AuthorRuntimeBusinessWorkerV1","AuthorRuntimeBusinessExclusionBodyV1","AuthorRuntimeBusinessExclusionV1"}
class AuthorRuntimeBusinessClosureContracts(unittest.TestCase):
 @classmethod
 def setUpClass(cls):
  cls.s=json.loads((ROOT/'contracts/json-schema/dreamecho.schema.json').read_bytes()); cls.d=cls.s['$defs']
 def validator(self,n):return Draft202012Validator({'$ref':'#/$defs/'+n,'$defs':self.d})
 def test_business_exclusion_closed_types_are_additive_and_codegen_ready(self):
  self.assertTrue(NAMES<=self.d.keys()); restored=stage_document('856', 'schema')
  restored['$defs']=restore_pre_author_business_closure_definitions(restored['$defs'])
  restored['$defs']=restore_pre_player_text_budget_definitions(restored['$defs'])
  pin={'jcsSha256':'de2a4bb8b6306b7261abad3103d3c416ab640d4c63dd9fe0160309bce2c670fc'}
  self.assertEqual(len(restored['$defs']),843)
  self.assertEqual(hashlib.sha256(rfc8785.dumps(restored)).hexdigest(),pin['jcsSha256'])
  ts,py=render_types(self.s)
  for n in NAMES:self.assertIn(n,ts);self.assertIn(n,py)
 def test_business_exclusion_inverse_rejects_own_mutant_and_preserves_unregistered_sibling(self):
  definitions=deepcopy(self.d);definitions['UnregisteredSiblingSentinel']={'const':'preserved'}
  restored=restore_pre_author_business_closure_definitions(definitions)
  self.assertEqual(restored['UnregisteredSiblingSentinel'],{'const':'preserved'})
  definitions['AuthorRuntimeBusinessUserCauseV1']['properties']['sessionEpoch']={'type':'string'}
  with self.assertRaises(AssertionError):restore_pre_author_business_closure_definitions(definitions)
 def test_business_exclusion_three_actual_closed_examples(self):
  for kind in ('user','source','deadline'):
   with self.subTest(kind=kind):
    v=json.loads((ROOT/f'contracts/examples/accepted/AuthorRuntimeBusinessExclusionV1{kind.title()}.json').read_bytes())
    self.validator('AuthorRuntimeBusinessExclusionV1').validate(v)
    self.assertEqual(v['contentHash'],'sha256:'+hashlib.sha256(rfc8785.dumps(v['body'])).hexdigest())
 def test_business_exclusion_rejects_every_required_absence_null_and_extra(self):
  for n in NAMES:
   definition=self.d[n]
   if definition.get('type')!='object':continue
   example=json.loads((ROOT/'contracts/examples/accepted/AuthorRuntimeBusinessExclusionV1User.json').read_bytes())
   values={'AuthorRuntimeBusinessExclusionV1':example,'AuthorRuntimeBusinessExclusionBodyV1':example['body'],'AuthorRuntimeBusinessUserCauseV1':example['body']['cause'],'AuthorRuntimeBusinessDispatchClaimV1':example['body']['dispatchClaim'],'AuthorRuntimeBusinessTaskClaimV1':example['body']['currentTaskClaim'],'AuthorRuntimeBusinessWorkerV1':example['body']['worker']}
   for kind in ('Source','Deadline'):
    values['AuthorRuntimeBusiness'+kind+'CauseV1']=json.loads((ROOT/f'contracts/examples/accepted/AuthorRuntimeBusinessExclusionV1{kind}.json').read_bytes())['body']['cause']
   value=values[n]
   for key in definition['required']:
    for null in (False,True):
     bad=deepcopy(value)
     if null:bad[key]=None
     else:del bad[key]
     with self.subTest(type=n,key=key,null=null):self.assertFalse(self.validator(n).is_valid(bad))
   bad=deepcopy(value);bad['notCommitted']=True;self.assertFalse(self.validator(n).is_valid(bad))
 def test_business_exclusion_user_session_epoch_preserves_existing_zero_epoch(self):
  value=json.loads((ROOT/'contracts/examples/accepted/AuthorRuntimeBusinessExclusionV1User.json').read_bytes())['body']['cause']
  value['sessionEpoch']=0
  self.validator('AuthorRuntimeBusinessUserCauseV1').validate(value)
 def test_business_exclusion_cannot_claim_supplier_finality_or_mix_causes(self):
  v=json.loads((ROOT/'contracts/examples/accepted/AuthorRuntimeBusinessExclusionV1Source.json').read_bytes())
  for key,value in {'supplierFinality':'not_sent','ProviderUsageReceipt':{},'LOCAL_AUTHORIZED':True,'cost':0,'rawResult':'private'}.items():
   bad=deepcopy(v);bad['body'][key]=value
   with self.subTest(key=key):self.assertFalse(self.validator('AuthorRuntimeBusinessExclusionV1').is_valid(bad))
  for kind in ('user_cancelled','execution_deadline_reached','source_access_revoked','source_erased|user_cancelled'):
   bad=deepcopy(v);bad['body']['cause']['kind']=kind;self.assertFalse(self.validator('AuthorRuntimeBusinessExclusionV1').is_valid(bad))
  bad=deepcopy(v);bad['body']['cause']['resolvedState']='AVAILABLE';self.assertFalse(self.validator('AuthorRuntimeBusinessExclusionV1').is_valid(bad))
if __name__=='__main__':unittest.main()
