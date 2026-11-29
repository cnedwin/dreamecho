"""Negotiated transport candidates over actual HMAC HTTP; never booked usage."""
from contextlib import contextmanager
from copy import deepcopy
import hashlib
import http.client
import json
from threading import Thread
import time
import unittest

from dreamecho_agent_runtime.context import CanonicalValidator
from dreamecho_agent_runtime.execution.http_server import RuntimeHTTPConfig,create_server
from dreamecho_agent_runtime.model_adapters.provider import DeterministicFixtureProvider
from runtime_fixtures import ROOT,NOW
from test_http_transport import KEY,BEARER,PATH,request_body
from test_http_text_provider import IDENTITY,vendor,wire,send
from test_working_input import working_step,reseal

HEADER='X-DreamEcho-Runtime-Result'
VERSION='text-observation-v1'


class TextObservationTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):cls.validator=CanonicalValidator(ROOT/'contracts/json-schema/dreamecho.schema.json')

    def step(self,suffix='0'):
        step=working_step(suffix=suffix);step.sent_dispatch['providerIdentity']=IDENTITY;step.sent_dispatch['budget']['maxOutputTokens']=256
        reseal(step.context_pack,step.current_working_intent,step.execution_source_manifest,step.sent_dispatch)
        return step

    def provider(self,endpoint,**options):
        from test_http_text_provider import HTTPTextProviderTests
        helper=HTTPTextProviderTests();helper.validator=self.validator
        return helper.provider(endpoint,**options)

    @contextmanager
    def runtime(self,provider,**options):
        server=create_server(config=RuntimeHTTPConfig(port=0,mode='development-loopback',service_bearer=BEARER,authorization_hmac_key=KEY,**options),provider=provider,validator=self.validator,now=lambda:NOW)
        thread=Thread(target=server.serve_forever,kwargs={'poll_interval':.01},daemon=True);thread.start()
        try:yield server
        finally:server.shutdown();server.server_close();thread.join(timeout=1)

    def post(self,server,steps,versions=None):
        body=request_body(steps);connection=http.client.HTTPConnection('127.0.0.1',server.server_port,timeout=2)
        raw=json.dumps(body).encode()
        connection.putrequest('POST',PATH)
        for key,value in [('Content-Type','application/json'),('Authorization','Bearer '+BEARER),('Content-Length',str(len(raw))),('X-DreamEcho-Capability',body['steps'][0]['capabilityGrants'][0]['proof'])]:connection.putheader(key,value)
        for version in versions or []:connection.putheader(HEADER,version)
        connection.endheaders(raw);response=connection.getresponse();payload=response.read();status=response.status;headers=dict(response.getheaders());connection.close()
        return status,headers,payload,body

    def reply(self,handler,record,usage=None):
        user=json.loads(json.loads(record[2])['messages'][1]['content'])
        context=user['contextPack'];item={'kind':'dialogue','speakerCharacterId':context['readScope']['observerCharacterId'],'text':'Local transport candidate.','audience':context['outputAudience'],'sourceManifest':user['contributionManifest']}
        result={'id':'vendor-billing-item-1','object':'chat.completion','created':1,'model':'test-text-model-v1','choices':[{'index':0,'message':{'role':'assistant','content':json.dumps({'items':[item]})},'finish_reason':'stop'}]}
        if usage is not None:result['usage']=usage
        send(handler,result)

    def test_explicit_header_returns_closed_bound_observation_and_actual_payload_hashes(self):
        usage={'prompt_tokens':11,'completion_tokens':7,'total_tokens':18,'prompt_tokens_details':{'cached_tokens':3}}
        responses=[]
        def reply(h,r):self.reply(h,r,usage)
        with vendor(reply)as(endpoint,calls),self.runtime(self.provider(endpoint))as server:
            status,headers,raw,request=self.post(server,[self.step()],[VERSION]);result=json.loads(raw)
            self.assertEqual(status,200);self.assertEqual(headers.get(HEADER),VERSION)
            self.validator.validate('RuntimeTextExecutionResultV1',result)
            self.assertEqual(result['result']['status'],'proposed');self.assertEqual(len(result['observations']),1)
            dispatch=request['steps'][0]['sentDispatch'];obs=result['observations'][0]
            self.assertEqual({key:obs[key]for key in ('providerIdentity','providerCallId','dispatchAuthorizationId','executionFence','authorityGeneration')},{key:dispatch[key]for key in ('providerIdentity','providerCallId','dispatchAuthorizationId','executionFence','authorityGeneration')})
            self.assertEqual(obs['runtimeRequestHash'],dispatch['requestHash'])
            transport=obs['transport'];self.assertEqual(transport['state'],'response_received');self.assertEqual(transport['outputState'],'complete')
            self.assertEqual(transport['providerRequestHash'],'sha256:'+hashlib.sha256(calls[0][2]).hexdigest())
            self.assertEqual(transport['billingItemId'],'vendor-billing-item-1')
            self.assertEqual(transport['usage'],{'kind':'reported','inputTokens':11,'outputTokens':7,'totalTokens':18,'cachedInputTokens':3})
            self.assertNotIn(b'synthetic-local-secret',raw);self.assertNotIn(b'Bearer',raw)

    def test_omitted_header_preserves_old_body_and_explicit_absent_usage_is_not_zero(self):
        with vendor(self.reply)as(endpoint,calls):
            with self.runtime(self.provider(endpoint))as server:status,headers,raw,_=self.post(server,[self.step()])
            old=json.loads(raw);self.assertEqual(status,200);self.assertNotIn(HEADER,headers);self.assertNotIn('observations',old)
            self.validator.validate('RuntimeExecutionResult',old)
            with self.runtime(self.provider(endpoint))as server:status,headers,new_raw,_=self.post(server,[self.step()],[VERSION])
            new=json.loads(new_raw);self.assertEqual(new['result'],old)
            self.assertEqual(json.dumps(new['result'],ensure_ascii=False,separators=(',',':')).encode(),raw)
            self.assertEqual(new['observations'][0]['transport']['usage'],{'kind':'absent'})

    def test_unknown_or_duplicate_version_fails_before_any_provider_purchase(self):
        for versions in ([VERSION+'-unknown'],[''],[VERSION,VERSION]):
            with self.subTest(versions=versions),vendor(self.reply)as(endpoint,calls),self.runtime(self.provider(endpoint))as server:
                status,headers,raw,_=self.post(server,[self.step()],versions)
                self.assertEqual(status,400);self.assertEqual(json.loads(raw)['errorCode'],'DREAMECHO_REQUEST_INVALID');self.assertEqual(calls,[])
                self.assertNotIn(HEADER,headers)

    def test_missing_signed_output_budget_is_rejected_before_provider_call(self):
        step=self.step();del step.sent_dispatch['budget']['maxOutputTokens']
        reseal(step.context_pack,step.current_working_intent,step.execution_source_manifest,step.sent_dispatch)
        with vendor(self.reply)as(endpoint,calls),self.runtime(self.provider(endpoint))as server:
            status,headers,raw,_=self.post(server,[step],[VERSION])
            self.assertEqual(status,400);self.assertEqual(json.loads(raw)['errorCode'],'DREAMECHO_REQUEST_INVALID')
            self.assertEqual(calls,[]);self.assertNotIn(HEADER,headers)

    def test_local_synthetic_does_not_claim_external_transport_observation(self):
        step=working_step()
        with self.runtime(DeterministicFixtureProvider())as server:
            status,headers,raw,_=self.post(server,[step],[VERSION]);self.assertEqual(status,400)

    def test_timeout_without_receipt_is_unknown_not_a_zero_cost_receipt_and_not_replayed(self):
        def reply(h,r):time.sleep(.35);self.reply(h,r)
        with vendor(reply)as(endpoint,calls),self.runtime(self.provider(endpoint,config={'timeout_seconds':.15}))as server:
            status,headers,raw,_=self.post(server,[self.step()],[VERSION]);body=json.loads(raw)
            self.assertEqual(status,200);self.assertEqual(body['result']['status'],'provider_unknown')
            transport=body['observations'][0]['transport'];self.assertEqual(transport['state'],'unknown')
            self.assertEqual(transport['observedResponseBytes'],0);self.assertIsNone(transport['observedResponseBytesHash'])
            self.assertNotIn('providerResponseHash',transport);self.assertNotIn('usage',transport);self.assertNotIn('rawReceiptHash',transport)
            self.validator.validate('RuntimeTextExecutionResultV1',body)
            status,_,again,_=self.post(server,[self.step()],[VERSION]);replay=json.loads(again)
            self.assertEqual(replay['result']['status'],'rejected');self.assertEqual(replay['observations'],[]);self.assertEqual(len(calls),1)

    def test_request_budget_is_known_not_sent_and_outer_timeout_never_invents_a_receipt(self):
        with vendor(self.reply)as(endpoint,calls),self.runtime(self.provider(endpoint,config={'max_request_bytes':64}))as server:
            status,_,raw,_=self.post(server,[self.step()],[VERSION]);body=json.loads(raw)
            self.assertEqual(status,200);self.assertEqual(body['result']['status'],'provider_failed')
            self.assertEqual(body['observations'][0]['transport']['state'],'not_sent')
            self.assertEqual(body['observations'][0]['transport']['reason'],'request_budget_exceeded');self.assertEqual(calls,[])
        def reply(h,r):time.sleep(.12);self.reply(h,r)
        with vendor(reply)as(endpoint,calls),self.runtime(self.provider(endpoint),provider_timeout_seconds=.025)as server:
            status,_,raw,_=self.post(server,[self.step()],[VERSION]);body=json.loads(raw)
            self.assertEqual(status,200);self.assertEqual(body['result']['status'],'provider_unknown')
            self.assertEqual(body['observations'][0]['transport']['state'],'unknown')

    def test_two_signed_calls_keep_distinct_bindings_and_partial_failure_never_returns_candidates(self):
        count=[]
        def reply(h,r):
            count.append(1)
            if len(count)==2:time.sleep(.35)
            self.reply(h,r)
        with vendor(reply)as(endpoint,calls),self.runtime(self.provider(endpoint,config={'timeout_seconds':.15}))as server:
            status,_,raw,request=self.post(server,[self.step('0'),self.step('1')],[VERSION]);body=json.loads(raw)
            self.assertEqual(status,200);self.assertEqual(body['result']['status'],'provider_unknown');self.assertEqual(body['result']['proposals'],[])
            obs=body['observations'];self.assertEqual(len(obs),2)
            self.assertEqual([v['providerCallId']for v in obs],[v['sentDispatch']['providerCallId']for v in request['steps']])
            self.assertEqual([v['runtimeRequestHash']for v in obs],[v['sentDispatch']['requestHash']for v in request['steps']])
            self.assertEqual([v['transport']['state']for v in obs],['response_received','unknown'])

    def test_negative_legacy_branches_remain_byte_exact_without_negotiation(self):
        for budget in (True,False):
            with self.subTest(budget=budget),vendor(lambda h,r:send(h,{'error':{'message':'not a verified rejection'}},500))as(endpoint,calls):
                config={'max_request_bytes':64}if budget else {}
                with self.runtime(self.provider(endpoint,config=config))as server:status,headers,old,_=self.post(server,[self.step()])
                with self.runtime(self.provider(endpoint,config=config))as server:status,headers,new,_=self.post(server,[self.step()],[VERSION])
                self.assertEqual(status,200);wrapper=json.loads(new)
                self.assertEqual(json.dumps(wrapper['result'],ensure_ascii=False,separators=(',',':')).encode(),old)
                self.assertEqual(wrapper['result']['status'],'provider_failed'if budget else 'provider_unknown')

    def test_complete_but_unusable_vendor_output_preserves_reported_usage_without_a_candidate(self):
        step=self.step();user=step.context_pack
        from dreamecho_agent_runtime.model_adapters.provider import ProviderRequest
        request=ProviderRequest('x','x','x',json.dumps(user))
        body=wire(request);body['choices'][0]['finish_reason']='length'
        body['usage']={'prompt_tokens':3,'completion_tokens':2,'total_tokens':5}
        with vendor(lambda h,r:send(h,body))as(endpoint,calls),self.runtime(self.provider(endpoint))as server:
            status,_,raw,_=self.post(server,[step],[VERSION]);value=json.loads(raw)
            self.assertEqual(status,200);self.assertEqual(value['result']['status'],'provider_unknown');self.assertEqual(value['result']['proposals'],[])
            transport=value['observations'][0]['transport'];self.assertEqual(transport['state'],'response_received');self.assertEqual(transport['outputState'],'none')
            self.assertEqual(transport['usage'],{'kind':'reported','inputTokens':3,'outputTokens':2,'totalTokens':5,'cachedInputTokens':None})

    def test_each_attempt_observation_survives_bounded_shared_diagnostic_cache_eviction(self):
        with vendor(self.reply)as(endpoint,calls):
            provider=self.provider(endpoint);generate=provider.generate;seen=[]
            def invoke(request):
                result=generate(request);seen.append((request.provider_call_id,request.runtime_request_hash))
                if len(seen)==2:
                    with provider._observations_lock:provider._transports.pop(seen[0])
                return result
            provider.generate=invoke
            with self.runtime(provider)as server:
                status,_,raw,_=self.post(server,[self.step('0'),self.step('1')],[VERSION])
                self.assertEqual(status,200);value=json.loads(raw);self.assertEqual(len(value['observations']),2)
                self.assertEqual(value['result']['status'],'proposed');self.assertEqual(len(calls),2)

    def test_truncated_actual_bytes_are_diagnostic_not_a_provider_receipt(self):
        prefix=b'{"truncated":'
        def reply(h,r):
            h.send_response(200);h.send_header('Content-Type','application/json');h.send_header('Content-Length','100');h.end_headers();h.wfile.write(prefix)
        with vendor(reply)as(endpoint,calls),self.runtime(self.provider(endpoint))as server:
            status,_,raw,_=self.post(server,[self.step()],[VERSION]);value=json.loads(raw)
            self.assertEqual(status,200);transport=value['observations'][0]['transport']
            self.assertEqual(transport['state'],'unknown');self.assertEqual(transport['outputState'],'partial')
            self.assertEqual(transport['observedResponseBytes'],len(prefix));self.assertEqual(transport['observedResponseBytesHash'],'sha256:'+hashlib.sha256(prefix).hexdigest())
            self.assertNotIn('providerResponseHash',transport);self.assertNotIn('usage',transport)

    def test_new_protocol_without_installed_canonical_definitions_fails_before_purchase(self):
        document=json.loads((ROOT/'contracts/json-schema/dreamecho.schema.json').read_bytes())
        document['$defs']={key:value for key,value in document['$defs'].items()if not key.startswith('RuntimeText')}
        previous=self.validator;self.validator=CanonicalValidator.from_document(document)
        try:
            with vendor(self.reply)as(endpoint,calls),self.runtime(self.provider(endpoint))as server:
                status,headers,raw,_=self.post(server,[self.step()],[VERSION]);self.assertEqual(status,400);self.assertEqual(calls,[]);self.assertNotIn(HEADER,headers)
        finally:self.validator=previous

    def test_negotiated_total_result_budget_is_bounded_without_replaying_original_calls(self):
        def reply(h,r):
            user=json.loads(json.loads(r[2])['messages'][1]['content']);context=user['contextPack']
            item={'kind':'dialogue','speakerCharacterId':context['readScope']['observerCharacterId'],'text':'x'*8192,'audience':context['outputAudience'],'sourceManifest':user['contributionManifest']}
            send(h,{'id':'large-response','object':'chat.completion','created':1,'model':'test-text-model-v1','choices':[{'index':0,'message':{'role':'assistant','content':json.dumps({'items':[item]*32})},'finish_reason':'stop'}]})
        with vendor(reply)as(endpoint,calls),self.runtime(self.provider(endpoint,config={'max_response_bytes':1048576,'timeout_seconds':2}))as server:
            steps=[self.step(str(i))for i in range(4)]
            status,headers,raw,_=self.post(server,steps,[VERSION]);self.assertEqual(status,503);self.assertEqual(json.loads(raw)['errorCode'],'DREAMECHO_SERVICE_UNAVAILABLE')
            self.assertNotIn(HEADER,headers);self.assertLess(len(raw),4096);self.assertEqual(len(calls),4)
            status,_,raw,_=self.post(server,steps,[VERSION]);value=json.loads(raw)
            self.assertEqual(status,200);self.assertEqual(value['result']['status'],'rejected');self.assertEqual(value['observations'],[]);self.assertEqual(len(calls),4)
