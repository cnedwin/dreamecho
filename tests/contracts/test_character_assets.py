"""Closed character-library wire checks. Database authorization is tested separately."""
import ast, copy, hashlib, json, unittest
from pathlib import Path
import rfc8785
from jsonschema import Draft202012Validator,FormatChecker
from scripts.dreamecho_generate import render_types
R=Path(__file__).resolve().parents[2]
def digest(v):return 'sha256:'+hashlib.sha256(rfc8785.dumps(v)).hexdigest()
def fixtures():
 definition={'displayName':'Mira','publicDescription':'An observatory guide.','tags':['observatory'],'extensions':[{'namespace':'dreamecho.character','key':'resolve','schemaVersion':'1','value':{'kind':'integer','integer':7}}]}
 request={'definition':definition};ident='de_characterasset_'+'1'*26
 metadata={'characterAssetId':ident,'revision':1,'contentHash':digest(definition),'etag':'','status':'active','createdAt':'2026-10-31T04:00:00Z'}
 import base64
 metadata['etag']='"de-character-'+base64.urlsafe_b64encode(hashlib.sha256(rfc8785.dumps({'kind':'dreamecho.content.character_asset_etag.v1',**{k:metadata[k] for k in ('characterAssetId','revision','contentHash','status')}})).digest()).decode().rstrip('=')+'"'
 receipt={'operationId':'de_operation_'+'1'*26,'operationType':'character.create','targetId':'character-assets','idempotencyKey':'character_create_key_0001','requestFingerprint':digest({'kind':'dreamecho.content.character_asset.create.v1','request':request}),'previousMetadata':None,'metadata':metadata,'createdAt':metadata['createdAt']}
 return definition,request,metadata,receipt
class CharacterAssetContracts(unittest.TestCase):
 def setUp(self):
  self.s=json.loads((R/'contracts/json-schema/dreamecho.schema.json').read_bytes());self.api=json.loads((R/'contracts/openapi/public.openapi.json').read_bytes())
 def v(self,n):
  self.assertTrue(n in self.s['$defs'],'missing character asset type '+n)
  return Draft202012Validator({'$ref':'#/$defs/'+n,'$defs':self.s['$defs']},format_checker=FormatChecker())
 def test_definition_is_closed_with_finite_namespaced_extension_union(self):
  value=fixtures()[0];v=self.v('CharacterAssetDefinition');self.assertTrue(v.is_valid(value))
  for scalar in ({'kind':'text','text':'steady'},{'kind':'integer','integer':-1},{'kind':'boolean','boolean':True}):
   c=copy.deepcopy(value);c['extensions'][0]['value']=scalar;self.assertTrue(v.is_valid(c))
  for scalar in ({'kind':'json','value':{}},{'kind':'text','text':'x','script':'execute'},{'kind':'integer','integer':0.7},{'kind':'boolean','boolean':'true'}):
   c=copy.deepcopy(value);c['extensions'][0]['value']=scalar;self.assertFalse(v.is_valid(c))
  for extra in ('principalId','tenantId','region','permissions','prompt','avatarUrl'):self.assertFalse(v.is_valid({**value,extra:'injected'}))
  self.assertFalse(v.is_valid({**value,'publicDescription':''}))
 def test_original_queries_are_three_specific_branches_and_never_run_result(self):
  _,_,metadata,receipt=fixtures();v=self.v('CharacterAssetOriginalReadQuery')
  for operation in ('character.create','character.update','character.archive'):
   q={'operationType':operation,'targetId':'character-assets' if operation=='character.create' else metadata['characterAssetId'],'idempotencyKey':receipt['idempotencyKey'],'requestFingerprint':receipt['requestFingerprint']}
   self.assertTrue(v.is_valid(q));self.assertFalse(v.is_valid({**q,'targetId':'de_branch_'+'1'*26}))
  self.assertFalse(v.is_valid({**q,'operationType':'turn.create'}))
  self.assertTrue(self.v('CharacterAssetOriginalReadResult').is_valid({'kind':'not_located','resultIsNoncommitProof':False}))
  self.assertFalse(self.v('CharacterAssetOriginalReadResult').is_valid({'kind':'not_located','resultIsNoncommitProof':True}))
 def test_receipts_have_no_private_body_and_erased_result_cannot_contain_definition(self):
  definition,_,metadata,receipt=fixtures();snapshot={'availability':'available','metadata':metadata,'definition':definition}
  result={'kind':'located','receipt':receipt,'snapshot':snapshot}
  self.assertTrue(self.v('CharacterAssetWriteResult').is_valid(result))
  self.assertFalse(self.v('CharacterAssetReceipt').is_valid({**receipt,'definition':definition}))
  erased={'availability':'erased','metadata':metadata,'erasedAt':'2026-10-31T04:01:00Z'}
  self.assertTrue(self.v('CharacterAssetCommittedErased').is_valid({**result,'snapshot':erased}))
  self.assertFalse(self.v('CharacterAssetSnapshot').is_valid({**erased,'definition':definition}))
 def test_list_has_bounded_closed_query_and_no_implicit_scope(self):
  q={'search':'','tags':[],'status':'active','limit':20,'cursor':None};v=self.v('CharacterAssetListQuery');self.assertTrue(v.is_valid(q))
  for extra in ('principalId','region','tenantId','watermark','offset'):self.assertFalse(v.is_valid({**q,extra:'injected'}))
  for limit in (0,33,1.5):self.assertFalse(v.is_valid({**q,'limit':limit}))
  self.assertTrue(self.v('CharacterAssetList').is_valid({'items':[],'watermark':0,'nextCursor':None}))
 def test_character_references_are_optional_closed_authoring_dependencies(self):
  definition=json.loads((R/'contracts/examples/accepted/CreateContentPackageRequest.json').read_bytes())['definition'];raw=rfc8785.dumps(definition)
  self.assertTrue(self.v('ContentDefinition').is_valid(definition));self.assertEqual(raw,rfc8785.dumps(definition))
  ref={'characterId':'de_character_'+'0'*26,'characterAssetId':fixtures()[2]['characterAssetId'],'revision':1,'contentHash':fixtures()[2]['contentHash']}
  self.assertTrue(self.v('ContentDefinition').is_valid({**definition,'characterReferences':[ref]}))
  self.assertFalse(self.v('ContentCharacterReference').is_valid({**ref,'latest':True}))
  self.assertFalse(self.v('ContentCharacterReference').is_valid({**ref,'characterId':ref['characterAssetId']}))
 def test_fingerprints_and_etags_have_unambiguous_envelopes(self):
  _,request,metadata,receipt=fixtures()
  self.assertTrue(self.v('CharacterAssetCreateFingerprintInput').is_valid({'kind':'dreamecho.content.character_asset.create.v1','request':request}))
  self.assertTrue(self.v('CharacterAssetEtagInput').is_valid({'kind':'dreamecho.content.character_asset_etag.v1',**{k:metadata[k] for k in ('characterAssetId','revision','contentHash','status')}}))
  self.assertNotEqual(receipt['requestFingerprint'],digest({'kind':'dreamecho.content.character_asset.create.v1','request':{**request,'owner':'caller'}}))
  self.assertRegex(metadata['etag'],r'^"de-character-[A-Za-z0-9_-]{43}"$')
 def test_operations_are_explicit_author_and_read_queries_are_nonmutating(self):
  expected={'createCharacterAsset','getCharacterAssetHead','updateCharacterAsset','archiveCharacterAsset','readCharacterAssetRevision','readCharacterAssetOriginal','listCharacterAssets'}
  operations={op['operationId']:op for p in self.api['paths'].values() for op in p.values() if isinstance(op,dict) and 'operationId'in op}
  self.assertTrue(expected<=operations.keys(),'missing character operations')
  for name in expected:self.assertEqual(operations[name]['x-dreamecho-required-role'],'AUTHOR')
  for name in ('readCharacterAssetRevision','readCharacterAssetOriginal','listCharacterAssets'):
   self.assertTrue(operations[name]['x-dreamecho-read-only']);self.assertNotIn('x-dreamecho-idempotency',operations[name])
 def test_schema_stays_machine_codegen_expressible(self):
  self.v('CharacterAssetDefinition');Draft202012Validator.check_schema(self.s);_,py=render_types(self.s);ast.parse(py)
 def test_catalog_counter_exhaustion_is_distinct_and_search_is_single_line(self):
  self.assertTrue(self.v('CharacterCatalogExhaustedDetails').is_valid({'reason':'catalog_exhausted','maximum':9007199254740991}))
  self.assertFalse(self.v('CharacterCatalogExhaustedDetails').is_valid({'reason':'revision_exhausted','maximum':9007199254740991}))
  self.assertIn('DREAMECHO_CHARACTER_CATALOG_EXHAUSTED',self.s['$defs']['ErrorCode']['enum'])
  query={'search':'','tags':[],'status':'active','limit':20,'cursor':None};self.assertTrue(self.v('CharacterAssetListQuery').is_valid(query))
  self.assertFalse(self.v('CharacterAssetListQuery').is_valid({**query,'search':'Mira\n'}))
