"""R30 explicit adoption metadata; schemas are not body-read permission."""
from tests.contracts.historical_stages import stage_document
from tests.contracts.player_performance_turn_inventory import restore_pre_player_turn_definitions
from tests.contracts.logical_character_erasure_inventory import restore_pre_logical_character_erasure_definitions
from copy import deepcopy
import hashlib,json
from pathlib import Path
import unittest
from jsonschema import Draft202012Validator
import rfc8785

ROOT=Path(__file__).resolve().parents[2]

class GenerationAdoptionContracts(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.schema=json.loads((ROOT/'contracts/json-schema/dreamecho.schema.json').read_bytes())
        cls.corpus=json.loads((ROOT/'contracts/examples/policies/GenerationAdoptionGoldenCorpus.json').read_bytes())
    def validate(self,name,value):Draft202012Validator({'$defs':self.schema['$defs'],'$ref':'#/$defs/'+name}).validate(value)
    def valid(self,name,value):return Draft202012Validator({'$defs':self.schema['$defs'],'$ref':'#/$defs/'+name}).is_valid(value)
    def test_generation_adoption_closed_three_field_requests(self):
        for name,value in self.corpus['requests'].items():
            with self.subTest(name=name):self.validate('GenerationAdoptionRequestV1',value)
    def test_generation_adoption_rejects_authority_mixed_target_and_wrong_field(self):
        base=self.corpus['requests']['characterText']
        for mutation in (lambda v:v.update(wallet={'balance':'1'}),lambda v:v['target'].update(packageId='de_package_'+'0'*26),lambda v:v.update(field='synopsis'),lambda v:v['source'].update(resultContentHash=None),lambda v:v.update(autoPublish=True)):
            v=deepcopy(base);mutation(v);self.assertFalse(self.valid('GenerationAdoptionRequestV1',v))
        for key in base:
            v=deepcopy(base);del v[key];self.assertFalse(self.valid('GenerationAdoptionRequestV1',v))
    def test_generation_adoption_receipt_is_bodyless_original_not_current_authorization(self):
        receipt=self.corpus['receipt'];self.validate('GenerationAdoptionReceiptV1',receipt)
        self.validate('GenerationAdoptionOriginalResultV1',{'kind':'located','receipt':receipt})
        self.validate('GenerationAdoptionOriginalResultV1',{'kind':'not_located','resultIsNoncommitProof':False})
        for key in ('definition','payload','prompt','savedBody','sourceBody'):
            v=deepcopy(receipt);v[key]={};self.assertFalse(self.valid('GenerationAdoptionReceiptV1',v))
        self.assertNotIn('definition',json.dumps(receipt['metadata']))
    def test_generation_adoption_fingerprint_binds_entire_captured_definition(self):
        for name,request in self.corpus['requests'].items():
            descriptor={'kind':'dreamecho.content_generation.adopt.v1','ownerScopeHash':request['ownerScopeHash'],'source':request['source'],'target':request['target'],'field':request['field'],'definitionHash':'sha256:'+hashlib.sha256(rfc8785.dumps(request['definition'])).hexdigest()}
            self.assertEqual('sha256:'+hashlib.sha256(rfc8785.dumps(descriptor)).hexdigest(),self.corpus['fingerprints'][name])
    def test_generation_adoption_allows_only_the_replaced_text_field_to_be_empty(self):
        for name,field in [('characterText','publicDescription'),('worldSynopsis','synopsis')]:
            value=deepcopy(self.corpus['requests'][name]);value['definition'][field]='';self.validate('GenerationAdoptionRequestV1',value)
            value['definition']['displayName' if name=='characterText' else 'title']='';self.assertFalse(self.valid('GenerationAdoptionRequestV1',value))
    def test_generation_adoption_previous_definitions_remain_byte_semantically_identical(self):
        historical_defs = restore_pre_player_turn_definitions(stage_document('856', 'schema')['$defs'])
        from tests.contracts.generation_adoption_inventory import GENERATION_ADOPTION_DEFS, without_generation_adoption_definitions
        self.assertEqual(set(self.corpus['newDefinitions']),GENERATION_ADOPTION_DEFS)
        defs=without_generation_adoption_definitions(restore_pre_logical_character_erasure_definitions(historical_defs))
        self.assertEqual(len(defs),832)
        self.assertEqual('sha256:'+hashlib.sha256(rfc8785.dumps(defs)).hexdigest(),self.corpus['previousDefinitionsHash'])
