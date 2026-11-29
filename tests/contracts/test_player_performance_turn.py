"""PLAYER turn input/retail acceptance wire only; no payment or execution proof."""
from tests.contracts.historical_stages import stage_document
import copy
import hashlib
import json
from pathlib import Path
import unittest

import rfc8785
from tests.contracts.execution_closure_inventory import restore_pre_execution_closure_definitions
from jsonschema import Draft202012Validator, FormatChecker
from tests.contracts.player_performance_turn_inventory import restore_pre_player_turn_definitions

ROOT = Path(__file__).resolve().parents[2]
NEW_DEFS = {'PerformancePlayerTurnInputV1', 'PerformancePlayerTurnQuoteAcceptanceV1'}
LEGACY_PRICE = {'oneOf': [
    {'$ref': '#/$defs/QuoteAcceptance'},
    {'$ref': '#/$defs/SpendingAcceptance'},
    {'$ref': '#/$defs/FreeAcceptance'},
]}

def H(value):
    return 'sha256:' + hashlib.sha256(rfc8785.dumps(value)).hexdigest()


class PlayerPerformanceTurnContracts(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.schema = json.loads((ROOT/'contracts/json-schema/dreamecho.schema.json').read_bytes())
        cls.defs = restore_pre_execution_closure_definitions(cls.schema['$defs'])
        cls.corpus = json.loads((ROOT/'contracts/examples/policies/PlayerPerformanceTurnGoldenCorpus.json').read_bytes())

    def validator(self, name):
        self.assertIn(name, self.defs)
        return Draft202012Validator({'$ref':'#/$defs/'+name, '$defs':self.defs}, format_checker=FormatChecker())

    def test_explicit_retail_acceptance_enters_actual_turn_union(self):
        self.assertTrue(self.validator('CreateTurnRequest').is_valid(self.corpus['turn']))
        self.assertEqual(self.corpus['turn']['priceAcceptance'], self.corpus['acceptance'])
        self.assertEqual(self.defs['PriceAcceptance'], {'oneOf': LEGACY_PRICE['oneOf'] + [
            {'$ref':'#/$defs/PerformancePlayerTurnQuoteAcceptanceV1'}]})

    def test_new_input_is_closed_and_preserves_explicit_ack_omission(self):
        valid = self.validator('PerformancePlayerTurnInputV1')
        value = self.corpus['input']
        self.assertTrue(valid.is_valid(value))
        legacy = copy.deepcopy(value); del legacy['privatePlaytestCompilerPolicy']
        self.assertTrue(valid.is_valid(legacy))
        self.assertNotEqual(H(value), H(legacy))
        for field in ['schemaVersion','intent','locale']:
            missing = copy.deepcopy(value); del missing[field]
            self.assertFalse(valid.is_valid(missing), field)
            missing[field] = None
            self.assertFalse(valid.is_valid(missing), (field,'null'))
        for bad in [None,False,1,[],{},'v1']:
            self.assertFalse(valid.is_valid(bad))
        for bad in [1,True,None,'dreamecho.private_playtest.public_projection.unregistered']:
            self.assertFalse(valid.is_valid({**value,'privatePlaytestCompilerPolicy':bad}))
        for field in ['tenantId','principalId','modelId','provider','apiKey','price','modeKey','task','worldRevision','clientMessageId']:
            self.assertFalse(valid.is_valid({**value,field:'client supplied'}), field)

    def test_union_has_no_mixed_or_null_branches_and_no_physical_selector(self):
        valid = self.validator('PerformancePlayerTurnQuoteAcceptanceV1')
        value = self.corpus['acceptance']
        self.assertTrue(valid.is_valid(value))
        for field in value:
            missing = copy.deepcopy(value); del missing[field]
            self.assertFalse(valid.is_valid(missing),field)
            self.assertFalse(valid.is_valid({**value,field:None}),field)
        for name in ['quote','server_free_rule','spending_authorization','performance_quote|quote',1,False,None]:
            self.assertFalse(valid.is_valid({**value,'kind':name}))
        for field in ['acceptedQuoteId','ruleVersion','modelId','provider','cost','modeKey','offerKey','entitlementRevision','retryAuthorized']:
            self.assertFalse(valid.is_valid({**value,field:'untrusted'}),field)
            self.assertFalse(self.validator('PriceAcceptance').is_valid({**value,field:'untrusted'}),field)
        for field in ['quoteId','quoteTag','priceVersion','taskHash']:
            for suffix in ['\n','\r','\x00','\x7f']:
                self.assertFalse(valid.is_valid({**value,field:value[field]+suffix}),(field,repr(suffix)))

    def test_actual_typed_input_and_task_goldens_bind_whole_request(self):
        value = self.corpus['input']
        task = self.corpus['task']
        self.assertTrue(self.validator('PerformancePlayerTurnInputV1').is_valid(value))
        self.assertTrue(self.validator('PerformanceRetailTaskV1').is_valid(task))
        self.assertEqual(H(value),self.corpus['inputHash'])
        self.assertEqual(len(rfc8785.dumps(value)),self.corpus['inputCanonicalBytes'])
        self.assertEqual(task['inputHash'],self.corpus['inputHash'])
        self.assertEqual(task['inputCanonicalBytes'],self.corpus['inputCanonicalBytes'])
        self.assertEqual(H(task),self.corpus['taskHash'])
        self.assertEqual(self.corpus['acceptance']['taskHash'],H(task))
        projected = {'schemaVersion':'1','intent':self.corpus['turn']['intent'],'locale':self.corpus['turn']['locale'],'privatePlaytestCompilerPolicy':self.corpus['turn']['privatePlaytestCompilerPolicy']}
        self.assertEqual(projected,value)
        for field, changed in [('intent',{'type':'say','text':'Changed'}),('locale','zh'),('privatePlaytestCompilerPolicy','dreamecho.private_playtest.public_projection.v2')]:
            self.assertNotEqual(H({**value,field:changed}),H(value),field)
        for mode in ['quick_chat','deep_story','soul_mate']:
            changed = copy.deepcopy(task); changed['selection']['modeKey']=mode
            self.assertTrue(self.validator('PerformanceRetailTaskV1').is_valid(changed))
            if mode != task['selection']['modeKey']:
                self.assertNotEqual(H(changed),H(task))

    def test_legacy_price_branches_and_all_previous_definitions_remain_exact(self):
        self.assertTrue(NEW_DEFS <= self.defs.keys())
        old = stage_document('843', 'schema')['$defs']
        for name in NEW_DEFS: del old[name]
        current_price = old['PriceAcceptance']
        self.assertEqual(current_price,{'oneOf':LEGACY_PRICE['oneOf']+[{'$ref':'#/$defs/PerformancePlayerTurnQuoteAcceptanceV1'}]})
        old['PriceAcceptance'] = copy.deepcopy(LEGACY_PRICE)
        self.assertEqual(len(old),self.corpus['previousDefinitionCount'])
        self.assertEqual(H(old),self.corpus['previousDefinitionsHash'])
        for value in self.corpus['legacyPriceAcceptances']:
            self.assertTrue(self.validator('PriceAcceptance').is_valid(value))
        for bad in [
            {'kind':'performance_quote'},
            {**self.corpus['legacyPriceAcceptances'][0],**self.corpus['acceptance']},
            {**self.corpus['legacyPriceAcceptances'][2],**self.corpus['acceptance']},
        ]:
            self.assertFalse(self.validator('PriceAcceptance').is_valid(bad))

    def test_input_reuses_real_intents_with_no_prompt_escape_or_defaults(self):
        valid = self.validator('PerformancePlayerTurnInputV1')
        value = self.corpus['input']
        for text in ['é','e\u0301','🌌\n0 false null','x'*8192]:
            self.assertTrue(valid.is_valid({**value,'intent':{'type':'say','text':text}}))
        for text in ['', 'x'*8193, None,False,0]:
            self.assertFalse(valid.is_valid({**value,'intent':{'type':'say','text':text}}))
        choice = {'type':'choose','decisionPointId':'de_decisionpoint_'+'0'*26,'optionId':'de_option_'+'0'*26}
        self.assertTrue(valid.is_valid({**value,'intent':choice}))
        self.assertFalse(valid.is_valid({**value,'intent':{**choice,'price':'0'}}))
        for intent in [{'type':'author','instruction':'x'},{'type':'say','text':'x','readScope':{}},{'type':'say','text':'x','proposal':{}}]:
            self.assertFalse(valid.is_valid({**value,'intent':intent}))
        def walk(v):
            if isinstance(v,dict):
                self.assertNotIn('default',v)
                if 'const' in v:self.assertEqual(v.get('type'),'string')
                for k,child in v.items():
                    if not k.startswith('x-'):walk(child)
            elif isinstance(v,list):
                for child in v:walk(child)
        for name in NEW_DEFS:walk(self.defs[name])

    def test_exact_historical_inverse_rejects_unapproved_union_and_retained_mutants(self):
        definitions = stage_document('856', 'schema')['$defs']
        restored = restore_pre_player_turn_definitions(definitions)
        self.assertEqual(H(restored), self.corpus['previousDefinitionsHash'])
        self.assertEqual(restore_pre_player_turn_definitions(restored), restored)
        original = copy.deepcopy(definitions)
        for name in ['missing_new_type','missing_branch','reordered_old','duplicated_branch']:
            with self.subTest(mutant=name):
                changed = copy.deepcopy(definitions)
                if name == 'missing_new_type': del changed['PerformancePlayerTurnInputV1']
                elif name == 'missing_branch': changed['PriceAcceptance']['oneOf'].pop()
                elif name == 'reordered_old': changed['PriceAcceptance']['oneOf'][:2] = list(reversed(changed['PriceAcceptance']['oneOf'][:2]))
                else: changed['PriceAcceptance']['oneOf'].append(changed['PriceAcceptance']['oneOf'][-1])
                with self.assertRaises(AssertionError): restore_pre_player_turn_definitions(changed)
        for name in ['counter_bound','intent_order','turn_open','unregistered_sibling']:
            with self.subTest(mutant=name):
                changed = copy.deepcopy(definitions)
                if name == 'counter_bound': changed['Counter']['maximum'] -= 1
                elif name == 'intent_order': changed['PlayerIntent']['oneOf'].reverse()
                elif name == 'turn_open': changed['CreateTurnRequest']['additionalProperties'] = True
                else: changed['PerformancePlayerTurnUnregisteredSiblingV1'] = {'type':'string'}
                self.assertNotEqual(H(restore_pre_player_turn_definitions(changed)), self.corpus['previousDefinitionsHash'])
        self.assertEqual(definitions, original)

    def test_policy_declares_authoritative_freeze_and_separate_world_quota(self):
        self.assertTrue(NEW_DEFS <= self.defs.keys())
        input_policy = self.defs['PerformancePlayerTurnInputV1']['x-dreamecho-policy']
        policy = self.defs['PerformancePlayerTurnQuoteAcceptanceV1']['x-dreamecho-policy']
        self.assertEqual(input_policy['maximumCanonicalBytes'],262144)
        self.assertFalse(policy['schemaAuthorizesExecution'])
        self.assertFalse(policy['notLocatedAuthorizesRetry'])
        self.assertEqual(policy['actualRole'],'PLAYER')
        self.assertEqual(policy['capability'],'chat_text')
        self.assertTrue(policy['oneLogicalQuantityPerTurn'])
        self.assertTrue(policy['sameWalletAndAtomicQuotaClosure'])
        self.assertTrue(policy['inflightUsesAcceptedRouteSnapshot'])
        self.assertEqual(policy['quotaOwnerIdentity'],'Actual World turn/run/operation; never an invented AUTHOR performance operation.')


if __name__ == '__main__': unittest.main()
