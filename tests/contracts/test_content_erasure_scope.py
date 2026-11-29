"""Logical lineage withdrawal and owner body purge are distinct proof scopes."""
import copy,json,unittest
from pathlib import Path
from jsonschema import Draft202012Validator,FormatChecker
R=Path(__file__).resolve().parents[2]
class ContentErasureScopeContracts(unittest.TestCase):
 def setUp(self):self.s=json.loads((R/'contracts/json-schema/dreamecho.schema.json').read_bytes())
 def v(self,name):return Draft202012Validator({'$ref':'#/$defs/'+name,'$defs':self.s['$defs']},format_checker=FormatChecker())
 def test_both_erased_snapshot_shapes_require_one_explicit_finite_scope(self):
  for name in ('ContentDraftErasedSnapshot','ContentRevisionErased'):
   value=json.loads((R/f'contracts/examples/accepted/{name}.json').read_bytes());v=self.v(name)
   for scope in ('logical_revision','owner_body_hash'):self.assertTrue(v.is_valid({**value,'erasureScope':scope}))
   missing=copy.deepcopy(value);missing.pop('erasureScope',None);self.assertFalse(v.is_valid(missing))
   for scope in ('','all','unknown',None,[]):self.assertFalse(v.is_valid({**value,'erasureScope':scope}))
 def test_erasure_scope_is_not_a_request_receipt_or_available_body_field(self):
  self.assertTrue('ContentErasureScope' in self.s['$defs'])
  for name in ('ContentDraftCreationReceipt','ContentDraftUpdateReceipt','ContentRevisionAvailable'):
   value=json.loads((R/f'contracts/examples/accepted/{name}.json').read_bytes());self.assertFalse(self.v(name).is_valid({**value,'erasureScope':'owner_body_hash'}))
 def test_all_committed_erased_wrappers_reject_a_missing_scope_in_their_snapshot(self):
  for name in ('ContentPackageCreationErased','ContentDraftUpdateErased'):
   value=json.loads((R/f'contracts/examples/accepted/{name}.json').read_bytes());value['snapshot']['erasureScope']='logical_revision';self.assertTrue(self.v(name).is_valid(value));value['snapshot'].pop('erasureScope');self.assertFalse(self.v(name).is_valid(value))
