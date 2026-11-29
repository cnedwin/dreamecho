"""Closed AUTHOR contract and generator compatibility; no Core funding claim."""
from copy import deepcopy
import hashlib,json
from pathlib import Path
import unittest
from jsonschema import Draft202012Validator
import rfc8785
from scripts.dreamecho_generate import render_types

ROOT=Path(__file__).resolve().parents[2]
NAMES={'AuthorRuntimeCharacterBaselineV1','AuthorRuntimeWorldBaselineV1','AuthorRuntimeEditorBaselineV1','AuthorRuntimeInputReferenceV1','AuthorRuntimeResultReferenceV1','AuthorRuntimeDirectReferenceV1','AuthorRuntimeContextV1','AuthorRuntimeTextAuthorizationV1','AuthorRuntimeTextExecutionRequestV1','AuthorRuntimeTextResultBindingV1','AuthorRuntimeTextExecutionProposedV1','AuthorRuntimeTextExecutionNoCandidateV1','AuthorRuntimeTextExecutionResultV1'}

class AuthorRuntimeContracts(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.schema=json.loads((ROOT/'contracts/json-schema/dreamecho.schema.json').read_bytes());cls.defs=cls.schema['$defs']
        cls.corpus=json.loads((ROOT/'contracts/examples/policies/AuthorRuntimeTextGoldenCorpus.json').read_bytes())
    def validator(self,name):return Draft202012Validator({'$ref':'#/$defs/'+name,'$defs':self.defs})
    def test_closed_author_requests_and_candidate_examples(self):
        for name,value in self.corpus['requests'].items():
            with self.subTest(name=name):self.validator('AuthorRuntimeTextExecutionRequestV1').validate(value)
        self.validator('AuthorRuntimeTextExecutionResultV1').validate(self.corpus['proposed'])
    def test_all_author_required_keys_reject_absence_null_and_extra_world_authority(self):
        base=self.corpus['requests']['characterText'];validator=self.validator('AuthorRuntimeTextExecutionRequestV1')
        for branch in ('authorization','context','task'):
            for key in base[branch]:
                for missing in (True,False):
                    value=deepcopy(base)
                    if missing:del value[branch][key]
                    else:value[branch][key]=None
                    with self.subTest(branch=branch,key=key,missing=missing):self.assertFalse(validator.is_valid(value))
        for key in ('runId','turnId','capabilityGrants','authorSession','funding','LOCAL_AUTHORIZED'):
            value=deepcopy(base);value[key]=True
            with self.subTest(key=key):self.assertFalse(validator.is_valid(value))
    def test_direct_reference_and_baseline_are_closed_without_full_private_body(self):
        base=self.corpus['requests']['characterText'];validator=self.validator('AuthorRuntimeTextExecutionRequestV1')
        for change in (lambda v:v['context']['editorBaseline']['fields'].update(privateV3={'secret':True}),lambda v:v['context']['editorBaseline']['source'].update(kind='memory_account_input'),lambda v:v['authorization'].update(permission='proposal.submit'),lambda v:v['authorization'].update(audience='dreamecho-agent-runtime')):
            value=deepcopy(base);change(value);self.assertFalse(validator.is_valid(value))
    def test_candidate_hash_is_payload_only_and_no_business_success_claim(self):
        value=self.corpus['proposed'];raw=rfc8785.dumps(value['candidate'])
        self.assertEqual(value['candidateHash'],'sha256:'+hashlib.sha256(raw).hexdigest());self.assertEqual(value['candidateCanonicalBytes'],len(raw))
        for key in ('settlementId','commitReceipt','savedRevision','price','wallet'):
            changed=deepcopy(value);changed[key]=True;self.assertFalse(self.validator('AuthorRuntimeTextExecutionResultV1').is_valid(changed))
    def test_types_are_generated_from_only_additive_author_definitions(self):
        self.assertTrue(NAMES<=set(self.defs));ts,py=render_types(self.schema)
        for name in NAMES:
            with self.subTest(name=name):self.assertIn(name,ts);self.assertIn(name,py)
