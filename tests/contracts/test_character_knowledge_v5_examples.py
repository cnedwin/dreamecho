from copy import deepcopy
import json
import unittest
from pathlib import Path
from jsonschema import Draft202012Validator
from tests.contracts.character_knowledge_v5_inventory import restore_pre_character_knowledge_v5_examples

ROOT=Path(__file__).resolve().parents[2]
class CharacterKnowledgeV5Examples(unittest.TestCase):
 def test_examples_and_old_inventory(self):
  schema=json.loads((ROOT/'contracts/json-schema/dreamecho.schema.json').read_bytes())
  index=json.loads((ROOT/'contracts/examples/index.json').read_bytes())['cases']
  names=['valid_CharacterAssetDefinitionV5Knowledge200','invalid_CharacterAssetDefinitionV5Knowledge201','invalid_CharacterAssetDefinitionV4Knowledge65']
  for name,count,valid in zip(names,[200,201,65],[True,False,False]):
   case=next(c for c in index if c['name']==name)
   example=json.loads((ROOT/'contracts/examples'/case['file']).read_bytes())
   self.assertEqual(len(example['knowledge']['entries']),count)
   self.assertEqual(Draft202012Validator({'$ref':case['schema'],'$defs':schema['$defs']}).is_valid(example),valid)
   self.assertEqual(case['valid'],valid)
  previous=restore_pre_character_knowledge_v5_examples(index)
  self.assertFalse(any(c['name'] in names[:2] for c in previous))
  self.assertEqual(previous, [case for case in index if case['name'] not in names[:2]])
  self.assertTrue(any(c['name']==names[2] for c in previous))
  tampered=deepcopy(index);next(c for c in tampered if c['name']==names[0])['valid']=False
  with self.assertRaises(AssertionError):restore_pre_character_knowledge_v5_examples(tampered)

if __name__=='__main__':unittest.main()
