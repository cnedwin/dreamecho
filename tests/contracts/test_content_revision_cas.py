"""CAS wire shapes and independent JCS vectors; no claim of transaction execution."""
from __future__ import annotations
import ast, base64, copy, hashlib, json
from pathlib import Path
import unittest
import rfc8785
from jsonschema import Draft202012Validator, FormatChecker
from scripts.dreamecho_generate import render_types

ROOT=Path(__file__).resolve().parents[2]
DEFS=('ContentRevisionEntityTag','ContentRevisionMetadata','ContentRevisionAvailable','ContentRevisionErased','ContentRevisionSnapshot',
      'ContentDraftHead','UpdateContentDraftRequest','ContentDraftRevisionReadQuery','ContentDraftUpdateReadQuery',
      'ContentDraftUpdateReceipt','ContentDraftUpdateLocated','ContentDraftUpdateNotLocated','ContentDraftUpdateReadResult',
      'ContentDraftUpdateErased','ContentDraftUpdateFingerprintInput','ContentRevisionEtagInput',
      'ContentDraftEtagConflictDetails','ContentDraftRevisionExhaustedDetails')
ROUTES=(('/api/dreamecho/v1/content-packages/{packageId}/draft','get','getContentDraftHead','ContentDraftHead'),
        ('/api/dreamecho/v1/content-packages/{packageId}/draft','put','updateContentDraft','ContentDraftUpdateLocated'),
        ('/api/dreamecho/v1/content-draft-revision-read-queries','post','readContentDraftRevision','ContentRevisionSnapshot'),
        ('/api/dreamecho/v1/content-draft-update-read-queries','post','readContentDraftUpdate','ContentDraftUpdateReadResult'))

def digest(value):return 'sha256:'+hashlib.sha256(rfc8785.dumps(value)).hexdigest()
def vector():
    old=json.loads((ROOT/'contracts/examples/accepted/ContentDraftMetadata.json').read_text('utf-8'))
    definition=json.loads((ROOT/'contracts/examples/accepted/ContentDraftPackage.json').read_text('utf-8'))['definition']
    definition['title']='revision two'
    request={'definition':definition,'locale':'en-US'}
    meta={**old,'revision':2,'contentHash':digest(definition)}
    etag_input={'kind':'dreamecho.content.draft_etag.v1',**{k:meta[k] for k in ('packageId','draftId','revision','contentHash','locale')}}
    meta['etag']='"de-draft-'+base64.urlsafe_b64encode(hashlib.sha256(rfc8785.dumps(etag_input)).digest()).decode().rstrip('=')+'"'
    fingerprint_input={'kind':'dreamecho.content.package.update.v1','packageId':old['packageId'],'ifMatch':old['etag'],'request':request}
    receipt={'operationId':'de_operation_'+'1'*26,'operationType':'package.update','targetId':old['packageId'],
             'idempotencyKey':'draft_update_key_0001','requestFingerprint':digest(fingerprint_input),
             'previousMetadata':old,'metadata':meta,'createdAt':'2026-10-31T02:00:00Z'}
    available={'availability':'available','metadata':meta,'definition':definition}
    erased={'availability':'erased','erasureScope':'owner_body_hash','metadata':meta,'erasedAt':'2026-10-31T03:00:00Z'}
    return request,receipt,available,erased,fingerprint_input,etag_input

class ContentRevisionCASTests(unittest.TestCase):
    def setUp(self):
        self.schema=json.loads((ROOT/'contracts/json-schema/dreamecho.schema.json').read_text('utf-8'))
        self.api=json.loads((ROOT/'contracts/openapi/public.openapi.json').read_text('utf-8'))
    def validator(self,name):
        self.assertTrue(name in self.schema['$defs'],'CAS definition missing: '+name)
        return Draft202012Validator({'$ref':'#/$defs/'+name,'$defs':self.schema['$defs']},format_checker=FormatChecker())
    def test_exact_codegen_union_definitions_exist(self):
        for name in DEFS:self.validator(name)
        Draft202012Validator.check_schema(self.schema)
        _,python=render_types(self.schema);ast.parse(python)
    def test_new_revision_counter_is_safe_while_old_revision_one_is_unchanged(self):
        _,receipt,*_=vector();meta=receipt['metadata'];v=self.validator('ContentRevisionMetadata')
        for n in (1,2,9007199254740991):self.assertTrue(v.is_valid({**meta,'revision':n}))
        for n in (0,-1,1.5,9007199254740992,'2',True):self.assertFalse(v.is_valid({**meta,'revision':n}))
        self.assertFalse(self.validator('ContentDraftMetadata').is_valid(meta))
        self.assertFalse(v.is_valid({**meta,'definition':{}}))
    def test_erased_revision_cannot_carry_any_body_or_legacy_package(self):
        _,_,available,erased,*_=vector();v=self.validator('ContentRevisionSnapshot')
        self.assertTrue(v.is_valid(available));self.assertTrue(v.is_valid(erased))
        for extra in ('definition','package','text','snapshot'):self.assertFalse(v.is_valid({**erased,extra:available['definition']}))
        self.assertFalse(v.is_valid({**available,'erasedAt':erased['erasedAt']}))
    def test_update_receipt_is_metadata_only_and_operation_specific(self):
        _,receipt,available,*_=vector();v=self.validator('ContentDraftUpdateReceipt')
        self.assertTrue(v.is_valid(receipt))
        for field,value in [('definition',available['definition']),('snapshot',available),('operationType','package.create'),('targetId','content-packages'),('latestDraft',available)]:self.assertFalse(v.is_valid({**receipt,field:value}))
    def test_head_and_original_recovery_are_distinct_closed_contracts(self):
        _,receipt,available,erased,*_=vector();head={'metadata':receipt['metadata'],'headOperationId':receipt['operationId'],'snapshot':available}
        self.assertTrue(self.validator('ContentDraftHead').is_valid(head))
        self.assertFalse(self.validator('ContentDraftUpdateReadResult').is_valid(head))
        v=self.validator('ContentDraftUpdateReadResult')
        for snapshot in (available,erased):self.assertTrue(v.is_valid({'kind':'located','receipt':receipt,'snapshot':snapshot}))
        self.assertTrue(v.is_valid({'kind':'not_located','resultIsNoncommitProof':False}))
        self.assertFalse(v.is_valid({'kind':'not_located','resultIsNoncommitProof':True}))
        self.assertFalse(v.is_valid({'kind':'located','receipt':receipt,'latestDraft':available}))
    def test_update_410_only_admits_erased_original_proof(self):
        _,receipt,available,erased,*_=vector();v=self.validator('ContentDraftUpdateErased')
        self.assertTrue(v.is_valid({'kind':'located','receipt':receipt,'snapshot':erased}))
        self.assertFalse(v.is_valid({'kind':'located','receipt':receipt,'snapshot':available}))
    def test_read_query_never_accepts_scope_new_write_or_latest_selector(self):
        _,receipt,*_=vector();package=receipt['targetId']
        for name,query in [('ContentDraftRevisionReadQuery',{'packageId':package,'revision':2}),('ContentDraftUpdateReadQuery',{'packageId':package,'idempotencyKey':receipt['idempotencyKey'],'requestFingerprint':receipt['requestFingerprint']})]:
            v=self.validator(name);self.assertTrue(v.is_valid(query))
            for field in ('tenantId','principalId','region','definition','ifMatch','latest','operationId'):self.assertFalse(v.is_valid({**query,field:'untrusted'}))
    def test_fingerprint_and_etag_inputs_are_exact_and_target_tag_locale_sensitive(self):
        _,receipt,_,_,fp,etag=vector();v=self.validator('ContentDraftUpdateFingerprintInput')
        self.assertTrue(v.is_valid(fp));self.assertTrue(self.validator('ContentRevisionEtagInput').is_valid(etag))
        for field in ('idempotencyKey','tenantId','principalId','resultRevision','operationId'):self.assertFalse(v.is_valid({**fp,field:'caller-chosen'}))
        for tag in ('*','W/'+fp['ifMatch'],fp['ifMatch']+','+fp['ifMatch'],'"weak"'):self.assertFalse(v.is_valid({**fp,'ifMatch':tag}))
        for field,value in [('packageId','de_package_'+'2'*26),('ifMatch','"de-draft-'+'a'*43+'"')]:self.assertNotEqual(digest({**fp,field:value}),receipt['requestFingerprint'])
        changed=copy.deepcopy(fp);changed['request']['locale']='ja-JP';self.assertNotEqual(digest(changed),receipt['requestFingerprint'])
    def test_routes_lock_author_role_headers_no_store_and_readonly_semantics(self):
        for path,method,operation,response in ROUTES:
            self.assertTrue(path in self.api['paths'],'CAS route missing: '+path)
            self.assertTrue(method in self.api['paths'][path],'CAS method missing: '+method)
            op=self.api['paths'][path][method];self.assertEqual(op['operationId'],operation);self.assertEqual(op['x-dreamecho-required-role'],'AUTHOR')
            self.assertEqual(op['responses']['200']['content']['application/json']['schema']['$ref'].split('/')[-1],response)
            for r in op['responses'].values():self.assertEqual(r['headers']['Cache-Control']['schema']['const'],'no-store')
            headers={p['name']:p for p in op['parameters']}
            if method=='put':
                self.assertTrue(headers['If-Match']['required']);self.assertTrue(headers['Idempotency-Key']['required'])
                self.assertEqual(headers['If-Match']['schema']['$ref'].split('/')[-1],'ContentRevisionEntityTag')
                self.assertEqual(op['responses']['410']['content']['application/json']['schema']['$ref'].split('/')[-1],'ContentDraftUpdateErased')
                for code in ('400','409','412','422','428','503'):self.assertIn(code,op['responses'])
            else:
                self.assertTrue(op['x-dreamecho-read-only']);self.assertTrue(op['x-dreamecho-nonmutating']);self.assertNotIn('Idempotency-Key',headers);self.assertNotIn('If-Match',headers)
    def test_conflicts_and_safe_counter_exhaustion_have_bodyless_finite_details(self):
        self.assertIn('DREAMECHO_CONTENT_REVISION_EXHAUSTED',self.schema['$defs']['ErrorCode']['enum'])
        v=self.validator('ContentDraftRevisionExhaustedDetails')
        self.assertTrue(v.is_valid({'reason':'revision_exhausted','maxRevision':9007199254740991}))
        self.assertFalse(v.is_valid({'reason':'revision_exhausted','maxRevision':9007199254740992}))
        self.assertFalse(v.is_valid({'reason':'revision_exhausted','maxRevision':9007199254740991,'definition':{}}))
        self.assertTrue(self.validator('ContentDraftEtagConflictDetails').is_valid({'reason':'etag_conflict'}))

    def test_indexed_golden_vectors_bind_original_predecessor_and_complete_body(self):
        request,receipt,available,erased,fp,etag=vector()
        load=lambda name:json.loads((ROOT/f'contracts/examples/accepted/{name}.json').read_text('utf-8'))
        self.assertEqual(load('ContentDraftUpdateFingerprintInput'),fp)
        self.assertEqual(load('ContentRevisionEtagInput'),etag)
        self.assertEqual(load('ContentDraftUpdateLocated'),{'kind':'located','receipt':receipt,'snapshot':available})
        self.assertEqual(load('ContentDraftUpdateErased'),{'kind':'located','receipt':receipt,'snapshot':erased})
        self.assertEqual(receipt['metadata']['revision'],receipt['previousMetadata']['revision']+1)
        self.assertEqual(receipt['metadata']['draftId'],receipt['previousMetadata']['draftId'])
        self.assertEqual(fp['ifMatch'],receipt['previousMetadata']['etag'])
        self.assertEqual(receipt['requestFingerprint'],'sha256:fcf96190d489e3842ff9677e39e273331b5fe33cb7a0a977bfb6aea65fb7455b')
        self.assertEqual(receipt['metadata']['contentHash'],'sha256:156584b47178f07ea3dfad00e6f0b530a46cc7c04ee86a0a056f9ab8bf0a984b')
        self.assertEqual(receipt['metadata']['etag'],'"de-draft-ttjdoyXX_3_XXPjHRXfDOBYRlEqYiQ2ds-SdQ8HssUg"')

if __name__=='__main__':unittest.main()
