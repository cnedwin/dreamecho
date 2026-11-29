"""D1 additive contracts are validated with the real Draft202012 validator."""
import json
from pathlib import Path
import unittest
from jsonschema import Draft202012Validator, FormatChecker

ROOT=Path(__file__).resolve().parents[2]

class D1ContractTests(unittest.TestCase):
    def setUp(self):
        self.schema=json.loads((ROOT/'contracts/json-schema/dreamecho.schema.json').read_text('utf-8'))

    def validator(self,name):
        self.assertTrue(name in self.schema['$defs'],'required D1 contract is absent: '+name)
        return Draft202012Validator({'$ref':'#/$defs/'+name,'$defs':self.schema['$defs']},format_checker=FormatChecker())

    def test_unavailable_presentation_cannot_carry_private_plan(self):
        value={'kind':'unavailable','runId':'de_run_'+'0'*26,'reason':'revoked'}
        v=self.validator('PresentationReadResult')
        self.assertTrue(v.is_valid(value))
        value['plan']={'privateText':'must not be returned'}
        self.assertFalse(v.is_valid(value))

    def test_working_intent_is_not_an_untyped_state_patch(self):
        v=self.validator('WorkingTurnIntent')
        self.assertFalse(v.is_valid({'turnId':'de_turn_'+'0'*26,'intent':{'type':'state_patch','wallet':'999'}}))

    def test_runtime_batch_requires_current_input_and_authorized_sources(self):
        v=self.validator('RuntimeExecutionRequest')
        self.assertFalse(v.is_valid({'schemaVersion':'1','steps':[{'contextPack':{}}]}))
        self.assertFalse(v.is_valid({'schemaVersion':'1','steps':[]}))

if __name__=='__main__':unittest.main()
