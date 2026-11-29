"""The fixture index uses the same exact fragments consumed by Go and Python."""
import json,unittest
from pathlib import Path
from jsonschema import Draft202012Validator,FormatChecker
R=Path(__file__).resolve().parents[2]
class CanonicalExampleReferences(unittest.TestCase):
 def test_every_example_selects_one_existing_exact_definition_fragment(self):
  schema=json.loads((R/'contracts/json-schema/dreamecho.schema.json').read_bytes());index=json.loads((R/'contracts/examples/index.json').read_bytes())
  for case in index['cases']:
   with self.subTest(case=case['name']):
    ref=case['schema'];self.assertTrue(isinstance(ref,str) and ref.startswith('#/$defs/'),'noncanonical example schema reference: '+str(ref))
    name=ref.removeprefix('#/$defs/');self.assertIn(name,schema['$defs'])
    validator=Draft202012Validator({'$ref':ref,'$defs':schema['$defs']},format_checker=FormatChecker())
    self.assertEqual(validator.is_valid(json.loads((R/'contracts/examples'/case['file']).read_bytes())),case['valid'])
