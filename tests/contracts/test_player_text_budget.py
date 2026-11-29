"""Internal PLAYER actor plan and parent budget; synthetic contract data only."""
from tests.contracts.historical_stages import stage_document
import copy
import hashlib
import json
from pathlib import Path
import unittest
import rfc8785
from jsonschema import Draft202012Validator, FormatChecker
from tests.contracts.execution_closure_inventory import restore_pre_execution_closure_definitions

ROOT = Path(__file__).resolve().parents[2]
NAMES = {'PlayerTextActorCallPlanV1', 'PlayerTextTurnBudgetBodyV1',
         'PlayerTextTurnBudgetV1', 'PlayerTextDispatchBindingV1'}
OLD_HASH = 'sha256:41ba796766f8d54f341127ace486f57cbb86b441ea4aba3b5bef79e81dd0263b'
H = lambda value: 'sha256:' + hashlib.sha256(rfc8785.dumps(value)).hexdigest()
ID = lambda kind, suffix='0': 'de_' + kind + '_' + suffix * 26
HASH = 'sha256:' + 'a' * 64

def sample_body():
    return {'schemaVersion':'1', 'kind':'dreamecho.player_text.turn_budget.v1',
        'scope':{'tenantId':ID('tenant'),'principalId':ID('principal'),'region':'local',
                 'instanceId':ID('instance'),'branchId':ID('branch')},
        'turnId':ID('turn'),'runId':ID('run'),'commitKey':ID('commit'),
        'requestFingerprint':HASH,'quoteId':ID('perfquote'),'taskHash':HASH,
        'acceptedRouteHash':HASH,'inputSourceId':ID('source'),'inputHash':HASH,
        'executionFence':1,'authorityGeneration':1,
        'acceptedAt':'2026-11-02T00:00:00.123456789Z',
        'deadlineAt':'2026-11-02T00:00:30.123456789Z',
        'normalCallLimit':2,'totalMaxOutputTokens':256,
        'supplierCurrency':'USD','totalSupplierUpperBoundMinor':14,
        'actors':[{'actorCharacterId':ID('character',c),'stepId':ID('step',c),
            'dispatchId':ID('dispatch',c),'providerCallId':ID('providercall',c),
            'consumptionOperationId':ID('operation',c),'callAttempt':1,
            'maxOutputTokens':128,'supplierUpperBoundMinor':7} for c in ['1','2']]}

def sample_binding():
    b=sample_body()
    return {'schemaVersion':'1','budget':{'body':b,'contentHash':H(b)},
        'actorCharacterId':b['actors'][0]['actorCharacterId'],
        'runtimeRequestHash':HASH,'factoryRouteHash':HASH,'physicalBindingHash':HASH,
        'providerIdentity':'http-text:'+'b'*64,
        'worldAuthorization':{'authorizationId':ID('worldtextauth'),'revision':1,
                              'configurationHash':HASH},
        'job':{'jobId':ID('job'),'claimId':ID('claim'),'workerId':ID('worker'),
               'leaseGeneration':1,'leaseServiceVersion':1},
        'authorizedAt':'2026-11-02T00:00:01Z','expiresAt':'2026-11-02T00:00:02Z'}

class PlayerTextBudgetContracts(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.schema=json.loads((ROOT/'contracts/json-schema/dreamecho.schema.json').read_bytes())
        cls.defs=cls.schema['$defs']

    def validator(self,name):
        self.assertTrue(name in self.defs,'missing canonical definition: '+name)
        return Draft202012Validator({'$ref':'#/$defs/'+name,'$defs':self.defs},format_checker=FormatChecker())

    def test_internal_budget_and_dispatch_binding_are_closed(self):
        values={'PlayerTextActorCallPlanV1':sample_body()['actors'][0],
                'PlayerTextTurnBudgetBodyV1':sample_body(),
                'PlayerTextTurnBudgetV1':sample_binding()['budget'],
                'PlayerTextDispatchBindingV1':sample_binding()}
        for name,value in values.items():
            with self.subTest(name=name):
                v=self.validator(name);self.assertTrue(v.is_valid(value))
                self.assertFalse(v.is_valid({**value,'retryAuthorized':True}))
                for key in value:
                    changed=copy.deepcopy(value);del changed[key]
                    self.assertFalse(v.is_valid(changed),key)
                    self.assertFalse(v.is_valid({**value,key:None}),key)

    def test_first_normal_actor_plan_never_pregrants_retry_or_extra(self):
        v=self.validator('PlayerTextActorCallPlanV1');actor=sample_body()['actors'][0]
        for value in [0,2,True,'1',None]:self.assertFalse(v.is_valid({**actor,'callAttempt':value}))
        for key in ['budgetKind','fallback','extraLimit','provider','apiKey','authorOperationId']:
            self.assertFalse(v.is_valid({**actor,key:'untrusted'}),key)
        for field in ['maxOutputTokens','supplierUpperBoundMinor']:
            for value in [-1,0,True,'1',None,9007199254740992,1.5]:
                self.assertFalse(v.is_valid({**actor,field:value}),(field,value))

    def test_parent_counters_have_exact_safe_bounds(self):
        v=self.validator('PlayerTextTurnBudgetBodyV1');b=sample_body()
        for value in [0,4,True,'2',None]:self.assertFalse(v.is_valid({**b,'normalCallLimit':value}))
        for value in [[],b['actors']*2]:self.assertFalse(v.is_valid({**b,'actors':value}))
        for key in ['executionFence','authorityGeneration','totalSupplierUpperBoundMinor']:
            for value in [0,-1,True,'1',9007199254740992,None]:
                self.assertFalse(v.is_valid({**b,key:value}),(key,value))
        for value in [0,98305,9007199254740991]:self.assertFalse(v.is_valid({**b,'totalMaxOutputTokens':value}))
        for value in ['usd','USD\n','USD\x00',1,None]:self.assertFalse(v.is_valid({**b,'supplierCurrency':value}))

    def test_no_client_purchase_or_world_runtime_protocol_is_extended(self):
        b=sample_body()
        for name in ['CreateTurnRequest','PerformanceRetailTaskV1','RuntimeExecutionRequest','AuthorRuntimeTextExecutionRequestV1']:
            self.assertFalse(self.validator(name).is_valid(b),name)
        self.assertFalse(self.validator('PriceAcceptance').is_valid({'kind':'player_text_budget','budgetHash':H(b)}))

    def test_nested_scope_and_original_ids_reject_kind_coercion_and_suffixes(self):
        v=self.validator('PlayerTextTurnBudgetBodyV1');b=sample_body()
        for key,value in b['scope'].items():
            for bad in [None,1,True,value+'\n']:
                changed=copy.deepcopy(b);changed['scope'][key]=bad
                self.assertFalse(v.is_valid(changed),(key,bad))
        for key in ['turnId','runId','commitKey','quoteId','inputSourceId','taskHash','acceptedRouteHash']:
            self.assertFalse(v.is_valid({**b,key:b[key]+'\n'}),key)
        changed=sample_binding();changed['worldAuthorization']['authorizationId']=ID('operation')
        self.assertFalse(self.validator('PlayerTextDispatchBindingV1').is_valid(changed))

    def test_budget_hash_covers_order_members_limits_and_original_fence(self):
        b=sample_body();original=H(b)
        for key,value in [('executionFence',2),('authorityGeneration',2),('totalMaxOutputTokens',255),
                          ('totalSupplierUpperBoundMinor',13),('supplierCurrency','EUR')]:
            self.assertNotEqual(H({**b,key:value}),original,key)
        changed=copy.deepcopy(b);changed['actors'].reverse();self.assertNotEqual(H(changed),original)
        changed=copy.deepcopy(b);changed['actors'][0]['maxOutputTokens']=127;self.assertNotEqual(H(changed),original)
        self.assertEqual(b['normalCallLimit'],len(b['actors']))
        self.assertEqual(b['totalMaxOutputTokens'],sum(a['maxOutputTokens'] for a in b['actors']))
        self.assertEqual(b['totalSupplierUpperBoundMinor'],sum(a['supplierUpperBoundMinor'] for a in b['actors']))
        self.validator('PlayerTextTurnBudgetV1')

    def test_schema_explicitly_leaves_cross_field_authority_to_core_and_sql(self):
        self.validator('PlayerTextTurnBudgetBodyV1')
        p=self.defs['PlayerTextTurnBudgetBodyV1']['x-dreamecho-policy']
        self.assertFalse(p['schemaAuthorizesExecution'])
        self.assertFalse(p['schemaEnforcesCrossFieldBindings'])
        self.assertEqual(p['normalAttemptsPerActor'],1)
        self.assertEqual(p['userPurchaseQuantity'],1)
        self.assertEqual(p['maxOutputTokensMeaning'],'Per physical actor TEXT call; parent totals sum the frozen actor plan.')
        self.assertTrue(p['unknownConsumesOriginalBudget'])
        self.assertTrue(p['supplierFinalitySeparateFromWorldCommit'])

    def test_all_previous_843_definitions_remain_exact(self):
        self.assertTrue(NAMES<=self.defs.keys())
        previous=restore_pre_execution_closure_definitions(stage_document('856', 'schema')['$defs'])
        self.assertEqual(len(previous),843)
        self.assertEqual(H(previous),OLD_HASH)

    def test_single_actor_world_is_not_rejected_by_the_new_budget(self):
        b=sample_body();b['actors']=b['actors'][:1]
        b['normalCallLimit']=1;b['totalMaxOutputTokens']=128;b['totalSupplierUpperBoundMinor']=7
        self.assertTrue(self.validator('PlayerTextTurnBudgetBodyV1').is_valid(b))

        actor=copy.deepcopy(b['actors'][0])
        for field,kind in [('actorCharacterId','character'),('stepId','step'),('dispatchId','dispatch'),('providerCallId','providercall'),('consumptionOperationId','operation')]:actor[field]=ID(kind,'3')
        b=sample_body();b['actors'].append(actor)
        b['normalCallLimit']=3;b['totalMaxOutputTokens']=384;b['totalSupplierUpperBoundMinor']=21
        self.assertTrue(self.validator('PlayerTextTurnBudgetBodyV1').is_valid(b))

    def test_independent_golden_is_exact_rfc8785_parent_budget(self):
        corpus=json.loads((ROOT/'contracts/examples/policies/PlayerTextBudgetGoldenCorpus.json').read_bytes())
        budget=corpus['budget']
        self.assertTrue(self.validator('PlayerTextTurnBudgetV1').is_valid(budget))
        self.assertEqual(H(budget['body']),budget['contentHash'])
        self.assertEqual(rfc8785.dumps(budget).decode(),corpus['canonicalBudgetUTF8'])
        self.assertEqual(len(rfc8785.dumps(budget)),corpus['budgetCanonicalBytes'])

    def test_exact_inverse_cannot_hide_partial_new_types_or_edited_old_types(self):
        from tests.contracts.player_text_budget_inventory import restore_pre_player_text_budget_definitions
        definitions = stage_document('856', 'schema')['$defs']
        old=restore_pre_execution_closure_definitions(definitions)
        self.assertEqual(H(old),OLD_HASH)
        self.assertEqual(restore_pre_player_text_budget_definitions(old),old)
        for kind in ['partial','new_type_edit']:
            changed=copy.deepcopy(definitions)
            if kind=='partial':del changed['PlayerTextActorCallPlanV1']
            else:changed['PlayerTextActorCallPlanV1']['properties']['callAttempt']['const']=2
            with self.assertRaises(AssertionError):restore_pre_player_text_budget_definitions(changed)
        for kind in ['old_type_edit','unregistered_sibling']:
            changed=copy.deepcopy(definitions)
            if kind=='old_type_edit':changed['CreateTurnRequest']['additionalProperties']=True
            else:changed['PlayerTextUnregisteredBudgetV1']={'type':'object'}
            self.assertNotEqual(H(restore_pre_execution_closure_definitions(changed)),OLD_HASH)
if __name__=='__main__':unittest.main()
