"""Real loopback HTTP components; never a paid supplier or business DB proof."""
import importlib.util
import http.client
from contextlib import contextmanager
from copy import deepcopy
from datetime import timedelta
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
from threading import Event,Thread
import time
import unittest

from dreamecho_agent_runtime.context import CanonicalValidator
from dreamecho_agent_runtime.execution import ActorStep,RuntimeExecutor
from dreamecho_agent_runtime.model_adapters.provider import DeterministicFixtureProvider,ProviderRequest
from runtime_fixtures import ROOT,NOW,ExplicitTestVerifier,fixture,seal
from test_working_input import working_step,reseal
from test_http_transport import request_body,KEY,BEARER,PATH

IDENTITY="http-text:"+"a"*64
SECRET="synthetic-local-secret-not-a-supplier-key"

@contextmanager
def vendor(reply):
    requests=[]
    class Handler(BaseHTTPRequestHandler):
        def log_message(self,*args):pass
        def do_POST(self):
            size=int(self.headers.get("Content-Length","0"))
            requests.append((self.path,dict(self.headers),self.rfile.read(size)))
            try:reply(self,requests[-1])
            except ConnectionError:pass  # Expected after a deliberate client deadline/abort.
    server=ThreadingHTTPServer(("127.0.0.1",0),Handler);server.daemon_threads=True
    thread=Thread(target=server.serve_forever,kwargs={"poll_interval":.01},daemon=True);thread.start()
    try:yield f"http://127.0.0.1:{server.server_port}/v1/chat/completions",requests
    finally:server.shutdown();server.server_close();thread.join(timeout=1)

def send(handler,body,status=200,headers=None):
    raw=body if isinstance(body,bytes) else json.dumps(body,ensure_ascii=False,separators=(",",":")).encode()
    handler.send_response(status);handler.send_header("Content-Type","application/json");handler.send_header("Content-Length",str(len(raw)))
    for name,value in (headers or {}).items():handler.send_header(name,value)
    handler.end_headers();handler.wfile.write(raw)

def wire(request,**changes):
    context=request.context_pack
    item={"kind":"dialogue","speakerCharacterId":context["readScope"]["observerCharacterId"],"text":"Public e\u0301 text 🌌","audience":context["outputAudience"],"sourceManifest":request.source_manifest}
    result={"id":"synthetic-response-1","object":"chat.completion","created":1,"model":"test-text-model-v1","choices":[{"index":0,"message":{"role":"assistant","content":json.dumps({"items":[item]},ensure_ascii=False)},"finish_reason":"stop"}]}
    result.update(changes);return result


class HTTPTextProviderTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):cls.validator=CanonicalValidator(ROOT/"contracts/json-schema/dreamecho.schema.json")

    def module(self):
        from dreamecho_agent_runtime.model_adapters import http_text
        return http_text

    def request(self,**kwargs):
        context,_,_=fixture()
        return ProviderRequest(step_id="actor-0",provider_call_id="de_providercall_"+"0"*26,provider_idempotency_key="original-provider-key-0123456789",context_json=json.dumps(context),deadline_at=(NOW+timedelta(seconds=30)).isoformat().replace("+00:00","Z"),**kwargs)

    def provider(self,endpoint,**options):
        m=self.module();fields={"provider_identity":IDENTITY,"endpoint":endpoint,"model":"test-text-model-v1","credential_reference":"local-test-secret-ref","max_output_tokens":1024,"timeout_seconds":.3,"development_loopback":True}
        fields.update(options.pop("config",{}))
        return m.HttpTextProvider(m.HttpTextConfig(**fields),resolve_secret=options.pop("resolve_secret",lambda ref:SECRET),validator=self.validator,now=lambda:NOW,**options)

    def test_explicit_http_text_provider_exists_without_default_network_configuration(self):
        self.assertIsNotNone(importlib.util.find_spec("dreamecho_agent_runtime.model_adapters.http_text"))

    def test_one_real_http_request_retains_call_identity_model_projection_and_unicode(self):
        request=self.request()
        with vendor(lambda h,r:send(h,wire(request))) as(endpoint,calls):
            p=self.provider(endpoint);items=p.generate(request)
            self.assertEqual(len(calls),1);path,headers,raw=calls[0];body=json.loads(raw)
            self.assertEqual(path,"/v1/chat/completions");self.assertEqual(headers["Idempotency-Key"],request.provider_idempotency_key)
            self.assertEqual(headers["X-DreamEcho-Provider-Call-Id"],request.provider_call_id)
            self.assertEqual(headers["Authorization"],"Bearer "+SECRET)
            self.assertEqual(body["model"],"test-text-model-v1");self.assertEqual(body["max_completion_tokens"],1024);self.assertIs(body["stream"],False)
            self.assertEqual(json.loads(body["messages"][1]["content"])["contextPack"],request.context_pack)
            self.assertEqual(items[0]["text"],"Public e\u0301 text 🌌");self.assertNotIn(SECRET,repr(p));self.assertNotIn(SECRET,repr(p.config))

    def test_actual_http_prompt_supplies_a_closed_machine_output_contract(self):
        request=self.request()
        with vendor(lambda h,r:send(h,wire(request)))as(endpoint,calls):
            self.provider(endpoint).generate(request)
            user=json.loads(json.loads(calls[0][2])["messages"][1]["content"])
            contract=user["outputContract"]
            self.assertEqual(contract["version"],"dreamecho.world_text.dialogue.v1")
            shape=contract["schema"];self.assertIs(shape["additionalProperties"],False)
            item=shape["properties"]["items"]["items"]
            self.assertEqual(set(item["required"]),{"kind","speakerCharacterId","text","audience","sourceManifest"})
            self.assertEqual(item["properties"]["speakerCharacterId"]["const"],request.context_pack["readScope"]["observerCharacterId"])
            self.assertEqual(item["properties"]["audience"]["const"],request.context_pack["outputAudience"])
            self.assertEqual(item["properties"]["sourceManifest"]["const"],request.source_manifest)
            self.assertEqual(item["properties"]["text"],{"type":"string","minLength":1,"maxLength":8192})
            self.assertEqual(shape["properties"]["items"]["maxItems"],32)
            self.assertNotIn("capabilityGrants",user);self.assertNotIn("sentDispatch",user)

    def test_configuration_has_no_endpoint_secret_or_insecure_remote_defaults(self):
        m=self.module()
        for change in ({"endpoint":"http://example.invalid/v1/chat/completions"},{"endpoint":"https://u:p@example.invalid/v1/chat/completions"},{"endpoint":"https://example.invalid/x?secret=value"},{"provider_identity":"alias-model"},{"max_output_tokens":True},{"timeout_seconds":float("inf")},{"max_in_flight":0},{"credential_reference":""}):
            with self.subTest(change=next(iter(change))):
                with self.assertRaises(ValueError):self.provider("http://127.0.0.1:1/v1/chat/completions",config=change)

    def test_missing_or_expired_deadline_never_resolves_secret_or_connects(self):
        m=self.module();calls=[];request=self.request()
        for deadline in (None,"invalid","2026-10-30T00:00:00Z"):
            bad=ProviderRequest(**{**request.__dict__,"deadline_at":deadline})
            p=self.provider("http://127.0.0.1:1/v1/chat/completions",resolve_secret=lambda ref:calls.append(ref)or SECRET)
            with self.assertRaises(m.HTTPProviderFailure) as caught:p.generate(bad)
            self.assertEqual(caught.exception.execution_kind,"not_sent")
        self.assertEqual(calls,[])

    def test_whole_request_budget_rejects_without_secret_or_silent_truncation(self):
        calls=[];m=self.module();p=self.provider("http://127.0.0.1:1/v1/chat/completions",config={"max_request_bytes":64},resolve_secret=lambda ref:calls.append(ref)or SECRET)
        with self.assertRaises(m.HTTPProviderFailure):p.generate(self.request())
        self.assertEqual(calls,[])

    def test_sent_timeout_is_unknown_and_executor_cannot_replan_or_repurchase(self):
        request=self.request();entered=Event();release=Event()
        def reply(h,r):entered.set();release.wait(1);send(h,wire(request))
        with vendor(reply)as(endpoint,calls):
            p=self.provider(endpoint,config={"timeout_seconds":.3});context,grants,dispatch=fixture();dispatch["providerIdentity"]=IDENTITY;seal(context,dispatch)
            engine=RuntimeExecutor(provider=p,validator=self.validator,now=lambda:NOW,verifier=ExplicitTestVerifier(),development_mode=True)
            step=ActorStep(context,grants,dispatch,0)
            results=[];thread=Thread(target=lambda:results.append(engine.execute([step])));started=time.monotonic();thread.start()
            try:
                self.assertTrue(entered.wait(.25),"actual local vendor must receive the original request before timeout")
                thread.join(timeout=.8);self.assertFalse(thread.is_alive());self.assertLess(time.monotonic()-started,.9)
                result=results[0];self.assertEqual(result.status,"provider_unknown");self.assertEqual(result.proposals,());self.assertEqual(len(calls),1)
                self.assertEqual(engine.execute([step]).status,"rejected");self.assertEqual(len(calls),1)
            finally:release.set();thread.join(timeout=1)

    def test_official_chat_completion_metadata_is_bounded_without_loosening_items(self):
        request=self.request();body=wire(request)
        body.update(service_tier="default",system_fingerprint="fp_synthetic")
        body["choices"][0].update(logprobs=None)
        body["choices"][0]["message"].update(refusal=None,annotations=[])
        body["usage"]={"prompt_tokens":19,"completion_tokens":10,"total_tokens":29,
            "prompt_tokens_details":{"cached_tokens":0,"audio_tokens":0},
            "completion_tokens_details":{"reasoning_tokens":0,"audio_tokens":0,"accepted_prediction_tokens":0,"rejected_prediction_tokens":0}}
        with vendor(lambda h,r:send(h,body))as(endpoint,calls):
            items=self.provider(endpoint).generate(request);self.assertEqual(items[0]["text"],"Public e\u0301 text 🌌");self.assertEqual(len(calls),1)
        for path,value in (("refusal","I cannot comply"),("annotations",[{"unsupported":"citation"}]),("tool_calls",[])):
            bad=deepcopy(body);bad["choices"][0]["message"][path]=value
            with self.subTest(path=path),vendor(lambda h,r:send(h,bad))as(endpoint,calls):
                with self.assertRaises(self.module().HTTPProviderUnknown):self.provider(endpoint).generate(request)

    def test_http_error_alone_never_proves_no_execution_or_attempts_a_backup(self):
        m=self.module()
        for status in (400,429,500):
            with self.subTest(status=status),vendor(lambda h,r:send(h,{"error":{"message":"private provider body"}},status))as(endpoint,calls):
                with self.assertRaises(m.HTTPProviderUnknown)as caught:self.provider(endpoint).generate(self.request())
                self.assertEqual(len(calls),1);self.assertNotIn("private provider body",str(caught.exception))

    def test_only_independent_verified_terminal_rejection_is_known_and_has_no_internal_retry(self):
        m=self.module();seen=[]
        def verify(status,headers,body,call,key):seen.append((status,call,key));return status==429 and body==b'{"terminal":"rejected_not_executed"}'
        with vendor(lambda h,r:send(h,b'{"terminal":"rejected_not_executed"}',429))as(endpoint,calls):
            with self.assertRaises(m.HTTPProviderFailure)as caught:self.provider(endpoint,verified_rejection=verify).generate(self.request())
            self.assertEqual(caught.exception.execution_kind,"rejected_not_executed");self.assertEqual(len(calls),1);self.assertEqual(seen[0][1],self.request().provider_call_id)

    def test_redirect_is_not_followed_and_cannot_forward_credentials(self):
        m=self.module()
        with vendor(lambda h,r:send(h,{}))as(other,other_calls),vendor(lambda h,r:send(h,{},307,{"Location":other}))as(endpoint,calls):
            with self.assertRaises(m.HTTPProviderUnknown):self.provider(endpoint).generate(self.request())
            self.assertEqual(len(calls),1);self.assertEqual(other_calls,[])

    def test_response_budget_truncation_duplicates_partial_or_wrong_model_never_returns_a_candidate(self):
        m=self.module();request=self.request();valid=wire(request)
        bad=[b'{"id":"one","id":"two"}',b'{"truncated":',wire(request,model="different-model")]
        partial=deepcopy(valid);partial["choices"][0]["finish_reason"]="length";bad.append(partial)
        extra=deepcopy(valid);extra["choices"][0]["message"]["tool_calls"]=[];bad.append(extra)
        fraction=deepcopy(valid);fraction["created"]=1.25;bad.append(fraction)
        unsafe=deepcopy(valid);unsafe["created"]=9007199254740992;bad.append(unsafe)
        for index,body in enumerate(bad):
            with self.subTest(index=index),vendor(lambda h,r:send(h,body))as(endpoint,calls):
                with self.assertRaises(m.HTTPProviderUnknown):self.provider(endpoint).generate(request)
                self.assertEqual(len(calls),1)
        with vendor(lambda h,r:send(h,valid))as(endpoint,calls):
            with self.assertRaises(m.HTTPProviderUnknown):self.provider(endpoint,config={"max_response_bytes":32}).generate(request)

    def test_canonical_but_foreign_speaker_audience_or_source_is_not_accepted(self):
        m=self.module();request=self.request()
        for kind in ("speaker","audience","source","extra"):
            body=wire(request);items=json.loads(body["choices"][0]["message"]["content"])["items"]
            if kind=="speaker":items[0]["speakerCharacterId"]="de_character_"+"9"*26
            elif kind=="audience":items[0]["audience"]["scope"]["branchId"]="de_branch_"+"9"*26
            elif kind=="source":items[0]["sourceManifest"]["governanceRevision"]["sourceVersion"]="sha256:"+"9"*64
            else:items[0]["grantWallet"]=100
            body["choices"][0]["message"]["content"]=json.dumps({"items":items})
            with self.subTest(kind=kind),vendor(lambda h,r:send(h,body))as(endpoint,calls):
                with self.assertRaises(m.HTTPProviderUnknown):self.provider(endpoint).generate(request)

    def test_slow_drip_is_bound_by_one_original_deadline_not_each_read_timeout(self):
        m=self.module();request=self.request();body=json.dumps(wire(request)).encode()
        def reply(h,r):
            h.send_response(200);h.send_header("Content-Type","application/json");h.send_header("Content-Length",str(len(body)));h.end_headers()
            for byte in body:
                h.wfile.write(bytes([byte]));h.wfile.flush();time.sleep(.01)
        with vendor(reply)as(endpoint,calls):
            start=time.monotonic()
            with self.assertRaises(m.HTTPProviderUnknown):self.provider(endpoint,config={"timeout_seconds":.05}).generate(request)
            self.assertLess(time.monotonic()-start,.2);self.assertEqual(len(calls),1)

    def test_secret_resolution_is_bounded_and_late_secret_cannot_start_a_request(self):
        m=self.module();resolved=Event()
        def resolve(ref):resolved.wait(.2);return SECRET
        with vendor(lambda h,r:send(h,wire(self.request())))as(endpoint,calls):
            p=self.provider(endpoint,resolve_secret=resolve,config={"timeout_seconds":.03})
            with self.assertRaises(m.HTTPProviderUnknown):p.generate(self.request())
            resolved.set();time.sleep(.03);self.assertEqual(calls,[])

    def test_active_connection_capacity_is_bounded_and_never_creates_an_untracked_retry(self):
        m=self.module();entered=Event();release=Event();request=self.request()
        def reply(h,r):entered.set();release.wait(.2);send(h,wire(request))
        with vendor(reply)as(endpoint,calls):
            p=self.provider(endpoint,config={"max_in_flight":1,"timeout_seconds":.1});errors=[]
            def invoke():
                try:p.generate(request)
                except Exception as error:errors.append(error)
            thread=Thread(target=invoke);thread.start();self.assertTrue(entered.wait(.1))
            try:
                with self.assertRaises(m.HTTPProviderFailure)as caught:p.generate(request)
                self.assertEqual(caught.exception.execution_kind,"not_sent");self.assertEqual(len(calls),1)
            finally:release.set();thread.join(timeout=1)

    def test_runtime_uses_earliest_verified_dispatch_or_grant_deadline_without_changing_wire(self):
        for index in range(3):
            context,grants,dispatch=fixture();values=[dispatch,*grants]
            expected="2026-10-31T00:01:01.000000001Z";values[index]["expiresAt"]=expected
            seen=[]
            class Recording(DeterministicFixtureProvider):
                def generate(self,request):seen.append(request.deadline_at);return super().generate(request)
            engine=RuntimeExecutor(provider=Recording(),validator=self.validator,now=lambda:NOW,verifier=ExplicitTestVerifier(),development_mode=True)
            self.assertEqual(engine.execute([ActorStep(context,grants,dispatch,0)]).status,"proposed")
            self.assertEqual(seen,[expected])

    def test_exact_submicrosecond_deadline_order_does_not_expand_the_grant(self):
        context,grants,dispatch=fixture();seen=[]
        dispatch["expiresAt"]="2026-10-31T00:01:01.000000009Z"
        grants[0]["expiresAt"]="2026-10-31T00:01:01.000000001Z"
        class Recording(DeterministicFixtureProvider):
            def generate(self,request):seen.append(request.deadline_at);return super().generate(request)
        engine=RuntimeExecutor(provider=Recording(),validator=self.validator,now=lambda:NOW,verifier=ExplicitTestVerifier(),development_mode=True)
        self.assertEqual(engine.execute([ActorStep(context,grants,dispatch,0)]).status,"proposed")
        self.assertEqual(seen,[grants[0]["expiresAt"]])

    def test_usage_observation_is_detached_reported_counts_and_never_a_price_or_proof(self):
        request=self.request();usage={"prompt_tokens":11,"completion_tokens":7,"total_tokens":18}
        with vendor(lambda h,r:send(h,wire(request,usage=usage)))as(endpoint,calls):
            provider=self.provider(endpoint);provider.generate(request)
            observation=provider.observation(request.provider_call_id)
            self.assertEqual(observation,{"transport":"response_received","usage":usage})
            observation["usage"]["prompt_tokens"]=0
            self.assertEqual(provider.observation(request.provider_call_id)["usage"],usage)
            self.assertIsNone(provider.observation("no-such-call"))
        for reported in (None,{"prompt_tokens":True,"completion_tokens":0,"total_tokens":1},{"prompt_tokens":1,"completion_tokens":2,"total_tokens":4},{"prompt_tokens":1,"completion_tokens":2,"total_tokens":3,"price":0}):
            with self.subTest(reported=reported),vendor(lambda h,r:send(h,wire(request,usage=reported)))as(endpoint,calls):
                with self.assertRaises(self.module().HTTPProviderUnknown):self.provider(endpoint).generate(request)

    def test_invalid_utf8_surrogates_deep_json_and_duplicate_escaped_keys_fail_closed(self):
        invalid=[b'\xff',b'{"id":"one","\\u0069d":"two"}',b'{"id":"\\ud800"}',b'['*65+b'0'+b']'*65]
        for index,body in enumerate(invalid):
            with self.subTest(index=index),vendor(lambda h,r:send(h,body))as(endpoint,calls):
                with self.assertRaises(self.module().HTTPProviderUnknown):self.provider(endpoint).generate(self.request())
                self.assertEqual(len(calls),1)

    def test_runtime_http_server_explicit_loopback_composition_checks_real_hmac_and_complete_working_input(self):
        from dreamecho_agent_runtime.execution.http_server import RuntimeHTTPConfig,create_server
        step=working_step(with_evidence=True);step.sent_dispatch["providerIdentity"]=IDENTITY
        reseal(step.context_pack,step.current_working_intent,step.execution_source_manifest,step.sent_dispatch)
        captured=ProviderRequest(step_id=step.sent_dispatch["stepId"],provider_call_id=step.sent_dispatch["providerCallId"],provider_idempotency_key=step.sent_dispatch["providerIdempotencyKey"],context_json=json.dumps(step.context_pack),working_intent_json=json.dumps(step.current_working_intent),execution_manifest_json=json.dumps(step.execution_source_manifest))
        with vendor(lambda h,r:send(h,wire(captured)))as(endpoint,calls):
            provider=self.provider(endpoint);config=RuntimeHTTPConfig(port=0,mode="development-loopback",service_bearer=BEARER,authorization_hmac_key=KEY)
            server=create_server(config=config,provider=provider,validator=self.validator,now=lambda:NOW)
            thread=Thread(target=server.serve_forever,kwargs={"poll_interval":.01},daemon=True);thread.start()
            try:
                body=request_body([step]);connection=http.client.HTTPConnection("127.0.0.1",server.server_port,timeout=2)
                connection.request("POST",PATH,json.dumps(body),headers={"Content-Type":"application/json","Authorization":"Bearer "+BEARER,"X-DreamEcho-Capability":body["steps"][0]["capabilityGrants"][0]["proof"]})
                response=connection.getresponse();result=json.loads(response.read());connection.close()
                self.assertEqual(response.status,200);self.assertEqual(result["status"],"proposed");self.assertIs(result["fixtureOnly"],True)
                self.validator.validate("RuntimeExecutionResult",result);self.assertEqual(len(calls),1)
                actual=json.loads(json.loads(calls[0][2])["messages"][1]["content"])
                self.assertEqual(actual.pop("outputContract")["version"],"dreamecho.world_text.dialogue.v1")
                self.assertEqual(actual,{"contextPack":step.context_pack,"currentWorkingIntent":step.current_working_intent,"contributionManifest":step.execution_source_manifest})
            finally:server.shutdown();server.server_close();thread.join(timeout=1)

    def test_production_mtls_and_loopback_gate_are_not_bypassed_by_any_provider_shape(self):
        from dreamecho_agent_runtime.execution.http_server import RuntimeHTTPConfig,_validate_config
        provider=self.provider("http://127.0.0.1:1/v1/chat/completions")
        base={"port":0,"service_bearer":BEARER,"authorization_hmac_key":KEY}
        with self.assertRaises(ValueError):_validate_config(RuntimeHTTPConfig(**base),provider)
        class Pretending:
            identity=IDENTITY;development_only=True
        with self.assertRaises(ValueError):_validate_config(RuntimeHTTPConfig(mode="development-loopback",**base),Pretending())
        with self.assertRaises(ValueError):_validate_config(RuntimeHTTPConfig(mode="development-loopback",host="0.0.0.0",**base),provider)
