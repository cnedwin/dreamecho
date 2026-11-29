"""Owner-only world draft directory; cursor is not authority or an original proof."""
import copy,json,unittest
from pathlib import Path
from jsonschema import Draft202012Validator,FormatChecker
R=Path(__file__).resolve().parents[2]
class ContentCatalogContracts(unittest.TestCase):
 def setUp(self):self.s=json.loads((R/'contracts/json-schema/dreamecho.schema.json').read_bytes());self.api=json.loads((R/'contracts/openapi/public.openapi.json').read_bytes())
 def v(self,name):
  self.assertTrue(name in self.s['$defs'],'missing catalog contract '+name)
  return Draft202012Validator({'$ref':'#/$defs/'+name,'$defs':self.s['$defs']},format_checker=FormatChecker())
 def test_closed_limit_cursor_query_has_no_scope_search_or_published_state(self):
  v=self.v('ContentPackageListQuery');q={'limit':20,'cursor':None};self.assertTrue(v.is_valid(q))
  for limit in (0,33,1.5):self.assertFalse(v.is_valid({**q,'limit':limit}))
  for extra in ('tenantId','principalId','region','search','watermark','published'):self.assertFalse(v.is_valid({**q,extra:'injected'}))
 def test_directory_returns_only_bounded_current_available_summaries(self):
  metadata=json.loads((R/'contracts/examples/accepted/ContentRevisionMetadata.json').read_bytes());item={'metadata':metadata,'title':'Current private world','updatedAt':'2026-10-31T04:00:00Z'};page={'items':[item],'watermark':1,'nextCursor':None};v=self.v('ContentPackageList');self.assertTrue(v.is_valid(page));self.assertTrue(v.is_valid({**page,'items':[],'watermark':0}))
  for extra in ('definition','body','synopsis','erasedTitle','published'):
   bad=copy.deepcopy(page);bad['items'][0][extra]='injected';self.assertFalse(v.is_valid(bad))
  self.assertFalse(v.is_valid({**page,'items':[item]*33}));self.assertFalse(v.is_valid({**page,'watermark':'2026-10-31T04:01:00Z'}))
 def test_catalog_post_is_explicit_author_read_only_without_idempotency(self):
  op=self.api['paths'].get('/api/dreamecho/v1/content-package-list-queries',{}).get('post',{});self.assertEqual(op.get('operationId'),'listContentPackages');self.assertEqual(op.get('x-dreamecho-required-role'),'AUTHOR');self.assertTrue(op.get('x-dreamecho-read-only'));self.assertNotIn('x-dreamecho-idempotency',op)
  self.assertEqual(op['requestBody']['content']['application/json']['schema']['$ref'],'../json-schema/dreamecho.schema.json#/$defs/ContentPackageListQuery')
