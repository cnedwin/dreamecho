from copy import deepcopy
import json,unittest
from pathlib import Path
from jsonschema import Draft202012Validator
from tests.contracts.content_transfer_inventory import CONTENT_TRANSFER_DIGESTS,restore_pre_content_transfer_definitions

ROOT=Path(__file__).resolve().parents[2]
class ContentTransferContracts(unittest.TestCase):
 def setUp(self):self.defs=json.loads((ROOT/'contracts/json-schema/dreamecho.schema.json').read_bytes())['$defs'];self.validator=Draft202012Validator({'$ref':'#/$defs/ContentTransferEnvelopeV1','$defs':self.defs})
 def envelope(self,kind,format):return {'format':'dreamecho.content-transfer','schemaVersion':'1','kind':kind,'originPlatform':'dreamecho','payloadFormat':format,'payloadJson':'{}','payloadSha256':'sha256:'+'a'*64,'sourceReference':{'sourceId':None,'sourceRevision':None},'sidecar':{'preservedFields':[],'diagnostics':[],'referenceBindings':[]}}
 def test_four_formats_have_exact_closed_kind_pairings(self):
  for kind,format in [('character','jtgo.role_content.v1'),('character','dreamecho.character_definition'),('world','jtgo.theater_definition.v1'),('world','dreamecho.world_definition')]:
   value=self.envelope(kind,format);self.assertTrue(self.validator.is_valid(value));value['kind']='character'if kind=='world'else'world';self.assertFalse(self.validator.is_valid(value))
 def test_source_metadata_is_string_or_explicit_null_and_sidecar_is_closed(self):
  good=self.envelope('character','jtgo.role_content.v1');good['sourceReference']={'sourceId':'9007199254740993123','sourceRevision':'9007199254740993124'};self.assertTrue(self.validator.is_valid(good))
  for mutate in [lambda d:d['sourceReference'].update(sourceId=123),lambda d:d['sidecar'].update(permission=True),lambda d:d['sidecar'].update(diagnostics=[{'severity':'warning','code':'A','path':'/x','message':'notice','extra':True}])]:
   value=deepcopy(good);mutate(value);self.assertFalse(self.validator.is_valid(value))
 def test_exact_transfer_inverse_does_not_hide_modified_or_unknown_objects(self):
  restored=restore_pre_content_transfer_definitions(self.defs);self.assertEqual(set(self.defs)-set(restored),set(CONTENT_TRANSFER_DIGESTS))
  changed=deepcopy(self.defs);changed['UnregisteredTransfer']={'const':'visible'};self.assertIn('UnregisteredTransfer',restore_pre_content_transfer_definitions(changed))
  for name in CONTENT_TRANSFER_DIGESTS:
   changed=deepcopy(self.defs);changed[name]['x-unreviewed']=True
   with self.assertRaises(AssertionError):restore_pre_content_transfer_definitions(changed)
if __name__=='__main__':unittest.main()
