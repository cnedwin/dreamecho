"""Wire/code-generation checks; this module does not certify database erasure."""
import ast,copy,hashlib,json,unittest
from pathlib import Path
import rfc8785
from jsonschema import Draft202012Validator,FormatChecker
from scripts.dreamecho_generate import render_types

ROOT=Path(__file__).resolve().parents[2]
NEW=('ExplicitPreferenceForgetRequest','ExplicitPreferenceForgetReceipt','ExplicitPreferenceForgetFingerprintInput',
     'ExplicitPreferenceForgetReadQuery','ClearedCurrentProfiles','ClearedAddressPreferenceView',
     'EmptyExplicitPreferenceSourceManifest','ProfileFactNotActiveDetails')
def digest(value):return 'sha256:'+hashlib.sha256(rfc8785.dumps(value)).hexdigest()
def fixture():
 request={'factId':'de_fact_'+'1'*26,'expectedProfileRevision':2,'reason':'user_requested'}
 receipt={'operationId':'de_operation_'+'2'*26,'operationType':'profile.preference.forget','targetId':'current-user-preferences',
  'idempotencyKey':'address_forget_key_0001','requestFingerprint':digest({'kind':'dreamecho.profile.explicit_preference.forget.v1','request':request}),
  'previousProfileRevision':2,'profileRevision':3,'erasedFactId':request['factId'],'erasedSourceId':'de_source_'+'1'*26,
  'erasedSourceRevision':1,'suppressionId':'de_suppression_'+'1'*26,'createdAt':'2026-10-31T02:02:00Z'}
 current=json.loads((ROOT/'contracts/examples/accepted/AvailableCurrentProfiles.json').read_bytes())
 gov={'scopeRevision':3,'sourceEpoch':3,'deletionEpoch':2,'suppressionEpoch':2,'purposeControlRevision':0,'permissionRevision':0}
 water={'sourceSequence':2,'profileRevision':3,'governanceRevision':gov,'cutoffAt':receipt['createdAt']}
 view=current['views'][0];view.update(profileRevision=3,facts=[],governanceRevision=gov,watermark=water)
 manifest={'sources':[],'governanceRevision':gov};view['sourceManifest']={'manifestHash':digest(manifest),**manifest}
 current.update(availability='cleared',profileRevision=3,governanceRevision=gov,watermark=water)
 return request,receipt,current

class ForgetExplicitPreferenceContracts(unittest.TestCase):
 def setUp(self):
  self.schema=json.loads((ROOT/'contracts/json-schema/dreamecho.schema.json').read_bytes())
  self.api=json.loads((ROOT/'contracts/openapi/public.openapi.json').read_bytes())
 def v(self,name):
  self.assertTrue(name in self.schema['$defs'],'missing forget type: '+name)
  return Draft202012Validator({'$ref':'#/$defs/'+name,'$defs':self.schema['$defs']},format_checker=FormatChecker())
 def test_closed_types_remain_codegen_expressible(self):
  for name in NEW:self.v(name)
  Draft202012Validator.check_schema(self.schema);_,py=render_types(self.schema);ast.parse(py)
 def test_forget_request_is_observed_fact_cas_without_caller_value_scope(self):
  req,_,_=fixture();v=self.v('ExplicitPreferenceForgetRequest');self.assertTrue(v.is_valid(req))
  for field in ('sourceId','source','value','tenantId','principalId','region','expectedRevision','branchId'):
   self.assertFalse(v.is_valid({**req,field:'injected'}))
  for reason in ('outdated','inaccurate','all_accounts'):self.assertFalse(v.is_valid({**req,'reason':reason}))
 def test_forget_receipt_is_specific_metadata_and_creates_no_unset_fact(self):
  _,receipt,_=fixture();v=self.v('ExplicitPreferenceForgetReceipt');self.assertTrue(v.is_valid(receipt))
  for field in ('factId','sourceId','value','text','profile','supersededFactIds','sourceBody'):
   self.assertFalse(v.is_valid({**receipt,field:'private'}))
  self.assertFalse(v.is_valid({**receipt,'operationType':'profile.preference.set'}))
  self.assertTrue(self.v('ExplicitPreferenceCommandReceipt').is_valid(receipt))
  self.assertEqual(self.schema['$defs']['ExplicitPreferenceCommandReceipt']['x-dreamecho-source-retirement-policy']['immutableRetirementKey'],['sourceId','sourceRevision'])
 def test_original_query_is_third_discriminated_branch_not_run_result(self):
  _,receipt,_=fixture();query={key:receipt[key] for key in ('operationType','idempotencyKey','requestFingerprint')}
  self.assertTrue(self.v('ExplicitPreferenceCommandReadQuery').is_valid(query))
  self.assertTrue(self.v('ExplicitPreferenceCommandReadResult').is_valid({'kind':'located','receipt':receipt}))
  self.assertFalse(self.v('ExplicitPreferenceCommandReadResult').is_valid({'kind':'not_located','resultIsNoncommitProof':True}))
  self.assertFalse(self.v('OperationRecoveryQuery').is_valid({'kind':'idempotency_key','originalIdempotencyKey':receipt['idempotencyKey'],'operationType':receipt['operationType'],'targetId':'current-user-preferences','payloadHash':receipt['requestFingerprint']}))
 def test_cleared_has_same_real_profile_positive_event_and_empty_sources(self):
  _,_,cleared=fixture();v=self.v('CurrentProfiles');self.assertTrue(v.is_valid(cleared))
  initial=json.loads((ROOT/'contracts/examples/accepted/UninitializedCurrentProfiles.json').read_bytes())
  for bad in ({**cleared,'profileRevision':0},{**cleared,'availability':'not_initialized'},{**cleared,'views':[]},{**initial,'availability':'cleared'}):
   self.assertFalse(v.is_valid(bad))
  bad=copy.deepcopy(cleared);bad['views'][0]['facts']=json.loads((ROOT/'contracts/examples/accepted/AvailableCurrentProfiles.json').read_bytes())['views'][0]['facts'];self.assertFalse(v.is_valid(bad))
  bad=copy.deepcopy(cleared);bad['views'][0]['sourceManifest']['sources']=json.loads((ROOT/'contracts/examples/accepted/AvailableCurrentProfiles.json').read_bytes())['views'][0]['sourceManifest']['sources'];self.assertFalse(v.is_valid(bad))
  self.assertEqual(cleared['views'][0]['profileId'],json.loads((ROOT/'contracts/examples/accepted/AvailableCurrentProfiles.json').read_bytes())['views'][0]['profileId'])
 def test_complete_fingerprint_and_empty_manifest_hash_are_independent_jcs(self):
  req,receipt,cleared=fixture();value={'kind':'dreamecho.profile.explicit_preference.forget.v1','request':req}
  self.assertEqual(receipt['requestFingerprint'],'sha256:3317777fce1be0b4d01d851c8e88d6914841f0110d4b4a4af83414979979aecf')
  self.assertTrue(self.v('ExplicitPreferenceForgetFingerprintInput').is_valid(value));self.assertEqual(digest(value),receipt['requestFingerprint'])
  for field in ('idempotencyKey','owner','sourceId'):self.assertFalse(self.v('ExplicitPreferenceForgetFingerprintInput').is_valid({**value,field:'injected'}))
  changed=copy.deepcopy(value);changed['request']['expectedProfileRevision']+=1;self.assertNotEqual(digest(changed),receipt['requestFingerprint'])
  m=cleared['views'][0]['sourceManifest'];self.assertEqual(m['manifestHash'],digest({key:m[key] for key in ('sources','governanceRevision')}))
 def test_public_forget_and_finite_error_are_canonical(self):
  path='/api/dreamecho/v1/explicit-preference-erasures';self.assertTrue(path in self.api['paths'],'missing forget operation')
  op=self.api['paths'][path]['post'];self.assertEqual(op['operationId'],'forgetExplicitPreference');self.assertEqual(op['x-dreamecho-required-role'],'PLAYER')
  self.assertEqual(op['requestBody']['content']['application/json']['schema']['$ref'].split('/')[-1],'ExplicitPreferenceForgetRequest')
  self.assertEqual(op['responses']['201']['content']['application/json']['schema']['$ref'].split('/')[-1],'ExplicitPreferenceForgetReceipt')
  self.assertEqual(op['x-dreamecho-request-fingerprint-input']['$ref'].split('/')[-1],'ExplicitPreferenceForgetFingerprintInput')
  self.assertTrue(any(p['name']=='Idempotency-Key' and p['required'] for p in op['parameters']))
  self.assertIn('DREAMECHO_PROFILE_FACT_NOT_ACTIVE',self.schema['$defs']['ErrorCode']['enum'])
  self.assertTrue(self.v('ProfileFactNotActiveDetails').is_valid({'reason':'fact_not_active'}))
 def test_generalized_event_policy_is_explicit_prelaunch_evolution(self):
  policy=self.schema['$defs']['CurrentProfiles']['x-dreamecho-contract-evolution'];self.assertEqual(policy['capability'],'dreamecho.explicit-account-address.v2')
  trace=json.loads((ROOT/'contracts/examples/policies/ExplicitPreferenceEventPolicy.json').read_bytes())['events']
  self.assertEqual([(e['event'],e['E'],e['S'],e['D']) for e in trace],[('set',1,1,0),('correct',2,2,1),('forget',3,2,2),('set',4,3,2),('forget',5,3,3),('set',6,4,3)])
  for event in trace:self.assertEqual(event['D'],event['S']-(1 if event['availability']=='available' else 0))
 def test_event_feasibility_boundary_corpus_uses_safe_differences(self):
  corpus=json.loads((ROOT/'contracts/examples/policies/ExplicitPreferenceEventPolicy.json').read_bytes())['snapshots']
  for case in corpus:
   e,s,d=case['E'],case['S'],case['D'];f=e-s
   feasible=1<=s<=e<=9007199254740991 and (d==s-1 and 0<=f<=s-1 if case['availability']=='available' else d==s and 1<=f<=s)
   self.assertEqual(feasible,case['valid'],case['name'])
 def test_shared_interval_corpus_preserves_real_event_effect_budgets(self):
  corpus=json.loads((ROOT/'contracts/examples/policies/ExplicitPreferenceEventPolicy.json').read_bytes())
  self.assertEqual(corpus['intervalRule'],self.schema['$defs']['CurrentProfiles']['x-dreamecho-account-event-policy']['interval'])
  for case in corpus['intervals']:
   b,a=case['previous'],case['next'];bf=b['E']-b['S'];af=a['E']-a['S'];df=af-bf;dd=a['D']-b['D']
   valid=a['E']>=b['E'] and a['S']>=b['S'] and dd>=0 and df>=0 and df<=dd and not(a['E']>b['E'] and a['availability']=='cleared' and df==0)
   self.assertEqual(valid,case['valid'],case['name'])

if __name__=='__main__':unittest.main()
