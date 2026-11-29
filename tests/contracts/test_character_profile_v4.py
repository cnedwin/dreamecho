from tests.contracts.historical_stages import stage_document
from copy import deepcopy
import hashlib,json,unittest
from pathlib import Path
import rfc8785
from jsonschema import Draft202012Validator
from tests.contracts.character_profile_v4_inventory import restore_pre_character_profile_v4_definitions
from tests.contracts.content_transfer_inventory import restore_pre_content_transfer_definitions

ROOT=Path(__file__).resolve().parents[2]
class CharacterProfileV4Contracts(unittest.TestCase):
 def setUp(self):self.defs=json.loads((ROOT/'contracts/json-schema/dreamecho.schema.json').read_bytes())['$defs'];self.card=json.loads((ROOT/'contracts/examples/accepted/CharacterAssetDefinitionV4.json').read_bytes())
 def valid(self,value):return Draft202012Validator({'$ref':'#/$defs/CharacterAssetDefinition','$defs':self.defs}).is_valid(value)
 def test_exact_capacity_append_preserves_the_complete_previous_856_definitions(self):
  previous=restore_pre_character_profile_v4_definitions(restore_pre_content_transfer_definitions(stage_document('865','schema')['$defs']))
  self.assertEqual(len(previous),856)
  self.assertEqual(hashlib.sha256(rfc8785.dumps(previous)).hexdigest(),'5f8dd48e9238a2a24b69d542525f1915a7fc59ddda5aaeb05a7009c71bc3cd58')
 def test_expanded_profile_validates_actual_fields_without_changing_root_catalog_tags(self):
  self.assertTrue(self.valid(self.card))
  for key,value in [('age',-2147483648),('age',None),('genreTags',['标签'+str(i)for i in range(20)]),('personalityTags',['界'*100])]:
   card=deepcopy(self.card);card['profile'][key]=value;self.assertTrue(self.valid(card))
  for key,value in [('age',2147483648),('age',True),('genreTags',['界'*101]),('personalityTags',['重复','重复'])]:
   card=deepcopy(self.card);card['profile'][key]=value;self.assertFalse(self.valid(card))
  card=deepcopy(self.card);card['tags']=['界'*41];self.assertFalse(self.valid(card))
  for version in ('2','3'):
   card=deepcopy(self.card);card['schemaVersion']=version;self.assertFalse(self.valid(card))
 def test_exact_inverse_keeps_unknown_and_prior_mutations_visible(self):
  for mutate in [lambda d:d['CharacterProfileV4']['properties']['age'].update(extra=True),lambda d:d['CharacterAssetDefinition']['oneOf'].reverse(),lambda d:d['GenerationAdoptionRequestV1']['oneOf'][0]['properties']['definition']['oneOf'][-1].update(extra=True)]:
   changed=deepcopy(self.defs);mutate(changed)
   with self.assertRaises(AssertionError):restore_pre_character_profile_v4_definitions(changed)
  changed=deepcopy(self.defs);changed['UnregisteredV4Sentinel']={'const':'kept'};self.assertIn('UnregisteredV4Sentinel',restore_pre_character_profile_v4_definitions(changed))
if __name__=='__main__':unittest.main()
