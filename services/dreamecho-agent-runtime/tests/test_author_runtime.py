"""Independent AUTHOR wire, actual HMAC permission boundary and loopback HTTP."""
from contextlib import contextmanager
from copy import deepcopy
from datetime import timedelta
import http.client,json,time,unittest
from threading import Event,Thread
from dreamecho_agent_runtime.context import CanonicalValidator
from runtime_fixtures import ROOT,NOW
from author_runtime_fixtures import KEY,BEARER,IDENTITY,CONFIG,RECIPE,request,seal,raw,digest
from test_http_text_provider import vendor,send

PATH='/internal/dreamecho/v1/author-text-executions'

class AuthorRuntimeTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):cls.validator=CanonicalValidator(ROOT/'contracts/json-schema/dreamecho.schema.json')

    @contextmanager
    def runtime(self,endpoint,**options):
        from dreamecho_agent_runtime.execution.author_runtime import AuthorRuntimeHTTPConfig,AuthorHttpTextProvider,create_author_server
        from dreamecho_agent_runtime.model_adapters.http_text import HttpTextConfig
        provider=AuthorHttpTextProvider(HttpTextConfig(provider_identity=IDENTITY,endpoint=endpoint,model='test-author-text-model-v1',credential_reference='local-author-secret',max_output_tokens=256,timeout_seconds=options.pop('timeout',.4),development_loopback=True),resolve_secret=options.pop('resolve_secret',lambda ref:'synthetic-author-provider-secret'),validator=self.validator,now=lambda:NOW)
        server=create_author_server(config=AuthorRuntimeHTTPConfig(port=0,mode='development-loopback',service_bearer=BEARER,authorization_hmac_key=KEY),provider=provider,validator=self.validator,configuration_hash=CONFIG,recipe_key='dreamecho_author_http_text_v1',recipe_version=RECIPE,now=lambda:NOW,**options)
        thread=Thread(target=server.serve_forever,kwargs={'poll_interval':.01},daemon=True);thread.start()
        try:yield server
        finally:server.shutdown();server.server_close();thread.join(timeout=1)

    def post(self,server,value,*,bearer=BEARER,path=PATH):
        connection=http.client.HTTPConnection('127.0.0.1',server.server_port,timeout=2)
        connection.request('POST',path,value if isinstance(value,bytes)else raw(value),headers={'Authorization':'Bearer '+bearer,'Content-Type':'application/json'})
        response=connection.getresponse();body=response.read();status=response.status;connection.close();return status,json.loads(body)

    def vendor(self,h,r,*,payload=None):
        body=json.loads(r[2]);user=json.loads(body['messages'][1]['content'])
        self.assertEqual(body['model'],'test-author-text-model-v1');self.assertEqual(body['max_completion_tokens'],128)
        self.assertNotIn('authorization',user);self.assertNotIn('task',user);self.assertNotIn('capabilityGrants',user);self.assertNotIn('runId',user)
        context=user['authorContext'];self.assertIn('editorBaseline',context);self.assertEqual(user['outputContract']['schema']['additionalProperties'],False)
        expected={'kind':'text','text':'Public e\u0301 candidate.'}if context['capability']=='ugc_text'else{'kind':'tags','tags':['quiet','bookshop']}
        value=payload if payload is not None else expected
        send(h,{'id':'author-http-1','object':'chat.completion','created':1,'model':'test-author-text-model-v1','choices':[{'index':0,'message':{'role':'assistant','content':json.dumps(value),'refusal':None,'annotations':[]},'logprobs':None,'finish_reason':'stop'}],'usage':{'prompt_tokens':12,'completion_tokens':4,'total_tokens':16,'prompt_tokens_details':{'cached_tokens':0,'audio_tokens':0},'completion_tokens_details':{'reasoning_tokens':0,'audio_tokens':0}},'service_tier':'default'})

    def test_actual_author_text_tags_and_world_synopsis_return_candidates_only(self):
        for kind,world in [('text',False),('tags',False),('text',True)]:
            with self.subTest(kind=kind,world=world),vendor(self.vendor)as(endpoint,calls),self.runtime(endpoint)as server:
                value=request(kind,world);self.validator.validate('AuthorRuntimeTextExecutionRequestV1',value)
                status,result=self.post(server,value);self.assertEqual(status,200);self.assertEqual(result['status'],'proposed');self.assertEqual(result['candidate']['kind'],kind)
                self.validator.validate('AuthorRuntimeTextExecutionResultV1',result);self.assertEqual(result['candidateHash'],digest(result['candidate']));self.assertEqual(result['candidateCanonicalBytes'],len(raw(result['candidate'])))
                self.assertEqual(result['binding']['anchor'],value['authorization']['anchor']);self.assertEqual(result['binding']['requestHash'],value['authorization']['requestHash'])
                self.assertEqual(result['transport']['usage']['kind'],'reported');self.assertEqual(len(calls),1)
                self.assertNotIn('settlementId',result);self.assertNotIn('funding',result);self.assertNotIn('sourceId',result['candidate'])
                self.assertEqual(self.post(server,value)[0],409);self.assertEqual(len(calls),1)

    def test_world_grant_tamper_permission_and_service_identity_cannot_purchase(self):
        with vendor(self.vendor)as(endpoint,calls),self.runtime(endpoint)as server:
            for mutate,resign in [(lambda v:v['authorization'].update(permission='proposal.submit'),True),(lambda v:v['authorization'].update(audience='dreamecho-agent-runtime'),True),(lambda v:v['context']['input'].update(instruction='tampered'),False),(lambda v:v['authorization'].update(configurationHash='sha256:'+'9'*64),True),(lambda v:v['authorization'].update(adapterVersion='sha256:'+'9'*64),True),(lambda v:v['authorization'].update(providerIdempotencyKey='unsafe\r\nheader-0123456789'),True)]:
                value=request();mutate(value)
                if resign:seal(value)
                status,result=self.post(server,value);self.assertIn(status,(400,403));self.assertEqual(calls,[])
            status,_=self.post(server,request(),bearer='wrong');self.assertEqual(status,401);self.assertEqual(calls,[])
            from test_http_transport import request_body
            status,_=self.post(server,request_body());self.assertEqual(status,400);self.assertEqual(calls,[])
            status,_=self.post(server,request(),path='/internal/dreamecho/v1/runtime-executions');self.assertEqual(status,404);self.assertEqual(calls,[])

    def test_author_target_source_hash_order_and_full_reference_payloads_are_not_guessed(self):
        bad=[]
        value=request();value['authorization']['targetField']='synopsis';bad.append(value)
        value=request();value['context']['editorBaseline']['source']['revision']=2;bad.append(value)
        value=request();value['task']['purpose']['editor']={'kind':'scratch','editorDraftKey':'scratch-0123456789','editGeneration':0,'contentHash':'sha256:'+'b'*64};bad.append(value)
        value=request('tags',True);bad.append(value)
        value=request();source=deepcopy(value['authorization']['anchor']['inputSource']);source['ownerScopeHash']='sha256:'+'9'*64
        value['context']['input']['referenceSources']=[source];value['context']['directReferences']=[{'source':source,'kind':'RESULT','payload':{'kind':'text','text':'Foreign body.'}}];bad.append(value)
        with vendor(self.vendor)as(endpoint,calls),self.runtime(endpoint)as server:
            for index,value in enumerate(bad):
                with self.subTest(index=index):seal(value);status,_=self.post(server,value);self.assertIn(status,(400,403));self.assertEqual(calls,[])

    def test_expired_or_unbounded_grant_and_output_parameters_reject_before_http(self):
        with vendor(self.vendor)as(endpoint,calls),self.runtime(endpoint)as server:
            for expiry,tokens in [((NOW-timedelta(seconds=1)).isoformat().replace('+00:00','Z'),128),((NOW+timedelta(seconds=121)).isoformat().replace('+00:00','Z'),128),((NOW+timedelta(seconds=30)).isoformat().replace('+00:00','Z'),257)]:
                value=request();value['authorization']['expiresAt']=expiry;value['task']['parameters']['maxOutputTokens']=tokens;value['context']['parameters']['maxOutputTokens']=tokens;seal(value)
                status,_=self.post(server,value);self.assertIn(status,(400,403));self.assertEqual(calls,[])

    def test_tags_over_frozen_max_and_foreign_result_fields_never_become_candidate(self):
        for payload in ({'kind':'tags','tags':['a','b','c']},{'kind':'tags','tags':['a'],'wallet':100},{'kind':'text','text':'wrong capability'}):
            with self.subTest(payload=payload),vendor(lambda h,r:self.vendor(h,r,payload=payload))as(endpoint,calls),self.runtime(endpoint)as server:
                status,result=self.post(server,request('tags'));self.assertEqual(status,200);self.assertEqual(result['status'],'unknown');self.assertIsNone(result['candidate']);self.assertEqual(len(calls),1)

    def test_actual_sent_timeout_retains_unknown_and_never_retries_or_returns_a_late_candidate(self):
        entered,release=Event(),Event()
        def reply(h,r):entered.set();release.wait(1);self.vendor(h,r)
        with vendor(reply)as(endpoint,calls),self.runtime(endpoint,timeout=.25)as server:
            results=[];value=request();thread=Thread(target=lambda:results.append(self.post(server,value)));thread.start()
            try:
                self.assertTrue(entered.wait(.2));thread.join(timeout=.8);self.assertFalse(thread.is_alive());status,result=results[0]
                self.assertEqual(status,200);self.assertEqual(result['status'],'unknown');self.assertIsNone(result['candidate']);self.assertEqual(result['transport']['state'],'unknown')
                status,_=self.post(server,value);self.assertEqual(status,409);self.assertEqual(len(calls),1)
            finally:release.set();thread.join(timeout=1)

    def test_complete_context_budget_and_closed_no_world_fields_reject_whole(self):
        with vendor(self.vendor)as(endpoint,calls),self.runtime(endpoint)as server:
            value=request();value['context']['privateV3']={'private':'not authorized'};seal(value)
            self.assertEqual(self.post(server,value)[0],400);self.assertEqual(calls,[])
            # Complete valid-scalar references exceed1MiB; no tail is dropped to fit.
            value=request();refs=[]
            for index in range(5):
                payload={'kind':'text','text':'🌌'*55000};source={'ownerScopeHash':value['authorization']['anchor']['ownerScopeHash'],'sourceId':'de_gensource_'+str(index)*26,'sourceRevision':1,'contentHash':digest(payload)}
                refs.append({'source':source,'kind':'RESULT','payload':payload})
            value['context']['directReferences']=refs;value['context']['input']['referenceSources']=[v['source']for v in refs];seal(value)
            self.assertEqual(self.post(server,value)[0],400);self.assertEqual(calls,[])

    def test_actual_direct_reference_payloads_remain_complete_and_in_declared_order(self):
        value=request();references=[]
        for index,text in enumerate(('First e\u0301 condition.','Second distinct conclusion.')):
            payload={'kind':'text','text':text};source={'ownerScopeHash':value['authorization']['anchor']['ownerScopeHash'],'sourceId':'de_gensource_'+str(index+1)*26,'sourceRevision':index+1,'contentHash':digest(payload)}
            references.append({'source':source,'kind':'RESULT','payload':payload})
        value['context']['directReferences']=references;value['context']['input']['referenceSources']=[v['source']for v in references];seal(value)
        def reply(h,r):
            actual=json.loads(json.loads(r[2])['messages'][1]['content'])['authorContext']
            self.assertEqual(actual,value['context']);self.vendor(h,r)
        with vendor(reply)as(endpoint,calls),self.runtime(endpoint)as server:
            self.assertEqual(self.post(server,value)[0],200);self.assertEqual(len(calls),1)
        bad=deepcopy(value);bad['context']['directReferences'].reverse();seal(bad)
        with vendor(reply)as(endpoint,calls),self.runtime(endpoint)as server:
            self.assertEqual(self.post(server,bad)[0],400);self.assertEqual(calls,[])

    def test_duplicate_dispatch_attempt_or_provider_key_cannot_create_a_second_http_call(self):
        for field in ('dispatchAuthorizationId','routingAttemptId','providerIdempotencyKey'):
            with self.subTest(field=field),vendor(self.vendor)as(endpoint,calls),self.runtime(endpoint)as server:
                first=request();self.assertEqual(self.post(server,first)[0],200)
                second=request(suffix='1');second['authorization'][field]=first['authorization'][field];seal(second)
                self.assertEqual(self.post(server,second)[0],409);self.assertEqual(len(calls),1)

    def next_attempt(self,first):
        second=request(suffix='1')
        second['authorization']['anchor']=deepcopy(first['authorization']['anchor'])
        second['authorization']['taskId']=first['authorization']['taskId']
        second['authorization']['attemptNumber']=2
        second['authorization']['budgetKind']='extra'
        return seal(second)

    def test_same_operation_distinct_attempt_is_blocked_while_in_flight_and_after_candidate(self):
        entered,release=Event(),Event()
        def reply(handler,received):
            entered.set();release.wait(2);self.vendor(handler,received)
        with vendor(reply)as(endpoint,calls),self.runtime(endpoint,timeout=1)as server:
            first=request();second=self.next_attempt(first);results=[]
            thread=Thread(target=lambda:results.append(self.post(server,first)));thread.start()
            try:
                self.assertTrue(entered.wait(1))
                self.assertEqual(self.post(server,second)[0],409)
                self.assertEqual(len(calls),1)
            finally:
                release.set();thread.join(timeout=2)
            self.assertFalse(thread.is_alive())
            self.assertEqual(results[0][1]['status'],'proposed')
            self.assertEqual(self.post(server,second)[0],409)
            self.assertEqual(len(calls),1)

    def test_same_operation_distinct_attempt_after_unknown_cannot_purchase(self):
        entered,release=Event(),Event()
        def reply(handler,received):
            entered.set();release.wait(2);self.vendor(handler,received)
        with vendor(reply)as(endpoint,calls),self.runtime(endpoint,timeout=.25)as server:
            first=request();results=[]
            thread=Thread(target=lambda:results.append(self.post(server,first)));thread.start()
            try:
                self.assertTrue(entered.wait(1));thread.join(timeout=1)
                self.assertFalse(thread.is_alive())
                self.assertEqual(results[0][1]['status'],'unknown')
                self.assertEqual(self.post(server,self.next_attempt(first))[0],409)
                self.assertEqual(len(calls),1)
            finally:
                release.set();thread.join(timeout=2)

    def test_same_operation_second_attempt_requires_completed_actual_not_sent(self):
        resolutions=[]
        def resolve(reference):
            resolutions.append(reference)
            return None if len(resolutions)==1 else 'synthetic-author-provider-secret'
        with vendor(self.vendor)as(endpoint,calls),self.runtime(endpoint,resolve_secret=resolve)as server:
            first=request();status,result=self.post(server,first)
            self.assertEqual(status,200);self.assertEqual(result['status'],'not_sent')
            self.assertEqual(result['transport']['state'],'not_sent');self.assertEqual(calls,[])
            status,result=self.post(server,self.next_attempt(first))
            self.assertEqual(status,200);self.assertEqual(result['status'],'proposed')
            self.assertEqual(len(calls),1)

    def test_same_operation_distinct_attempt_after_proposed_cannot_purchase(self):
        with vendor(self.vendor)as(endpoint,calls),self.runtime(endpoint)as server:
            first=request();self.assertEqual(self.post(server,first)[1]['status'],'proposed')
            self.assertEqual(self.post(server,self.next_attempt(first))[0],409)
            self.assertEqual(len(calls),1)
