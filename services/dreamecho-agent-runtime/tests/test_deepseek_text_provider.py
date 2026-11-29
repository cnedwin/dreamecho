"""DeepSeek protocol against a real local HTTP server, never a remote provider."""
from copy import deepcopy
import json
import time
from threading import Event, Thread
import unittest

from dreamecho_agent_runtime.context import CanonicalValidator
from dreamecho_agent_runtime.model_adapters.deepseek_text import DeepSeekHttpTextProvider
from dreamecho_agent_runtime.model_adapters.http_text import HttpTextConfig, HTTPProviderUnknown, HttpTextProvider
import test_http_text_provider as generic
from test_http_text_provider import vendor, send, wire, IDENTITY, SECRET
from runtime_fixtures import ROOT, NOW

class DeepSeekTextProviderTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls): cls.validator=CanonicalValidator(ROOT/"contracts/json-schema/dreamecho.schema.json")
    request=generic.HTTPTextProviderTests.request

    def provider(self, endpoint, **changes):
        fields=dict(provider_identity=IDENTITY,endpoint=endpoint,model="deepseek-flash",credential_reference="local-test-secret-ref",max_output_tokens=1024,timeout_seconds=.3,development_loopback=True)
        fields.update(changes)
        return DeepSeekHttpTextProvider(HttpTextConfig(**fields),resolve_secret=lambda _:SECRET,validator=self.validator,now=lambda:NOW)

    def response(self,request):
        result=wire(request,model="deepseek-flash",system_fingerprint="local-fingerprint")
        result["usage"]={"prompt_tokens":19,"completion_tokens":10,"total_tokens":29,"prompt_cache_hit_tokens":7,"prompt_cache_miss_tokens":12,"prompt_tokens_details":{"cached_tokens":7},"completion_tokens_details":{"reasoning_tokens":2}}
        result["choices"][0]["message"]["reasoning_content"]="DO_NOT_EXPOSE_REASONING"
        return result

    def test_explicit_profile_request_and_usage_receipt(self):
        request=self.request();reply=self.response(request)
        with vendor(lambda h,r:send(h,reply)) as (endpoint,calls):
            p=self.provider(endpoint);items=p.generate(request)
            self.assertEqual(len(calls),1);body=json.loads(calls[0][2])
            self.assertEqual(body["max_tokens"],1024);self.assertNotIn("max_completion_tokens",body)
            self.assertEqual(body["thinking"],{"type":"disabled"});self.assertIs(body["stream"],False)
            self.assertEqual(body["response_format"],{"type":"json_object"});self.assertEqual(body["model"],"deepseek-flash")
            self.assertEqual(items[0]["text"],"Public e\u0301 text 🌌")
            observed=p.transport_observation(request.provider_call_id,request.runtime_request_hash)
            self.assertEqual(observed["usage"],{"kind":"reported","inputTokens":19,"outputTokens":10,"totalTokens":29,"cachedInputTokens":7})
            self.assertEqual(observed["outputState"],"complete")
            self.assertNotIn("DO_NOT_EXPOSE_REASONING",json.dumps([items,observed,p.observation(request.provider_call_id)]))

    def test_system_prompt_matches_each_versioned_output_contract(self):
        fields=dict(provider_identity=IDENTITY,endpoint="http://127.0.0.1:1",model="deepseek-flash",credential_reference="local-test-secret-ref",max_output_tokens=2048,timeout_seconds=.3,development_loopback=True)
        config=HttpTextConfig(**fields)
        adapters=[HttpTextProvider(config,resolve_secret=lambda _:SECRET,validator=self.validator,now=lambda:NOW), DeepSeekHttpTextProvider(config,resolve_secret=lambda _:SECRET,validator=self.validator,now=lambda:NOW)]
        cases=[
            ("dreamecho.world_text.dialogue.v1",["items"],['single field "items"','authorized context']),
            ("dreamecho.world_text.persona_learning.v1",["items","privatePersonaCandidates"],["private current_goal candidate","public evidence only","do not infer account preferences"]),
            ("dreamecho.world_text.relationship_learning.v2",["items"],["l5_relationship memory candidate","public evidence groups","Do not infer account preferences or include private facts"]),
        ]
        for version,required,phrases in cases:
            user={"outputContract":{"version":version,"schema":{"type":"object","required":required}},"contextPack":{},"currentWorkingIntent":None,"contributionManifest":{}}
            with self.subTest(version=version):
                bodies=[json.loads(p._request_body(user,2048)) for p in adapters]
                for body in bodies:
                    self.assertEqual(json.loads(body["messages"][1]["content"]),user)
                    for phrase in phrases:self.assertIn(phrase,body["messages"][0]["content"])
                self.assertEqual(bodies[0]["messages"][0]["content"],bodies[1]["messages"][0]["content"])
                self.assertEqual(bodies[0]["max_completion_tokens"],2048)
                self.assertEqual(bodies[1]["max_tokens"],2048)
                self.assertEqual(bodies[1]["thinking"],{"type":"disabled"})
    def test_cache_and_extension_validation_fails_closed(self):
        request=self.request();valid=self.response(request)
        mutations=[lambda b:b["usage"].update(prompt_cache_miss_tokens=11),lambda b:b["usage"].update(prompt_cache_hit_tokens=True),lambda b:b["usage"]["prompt_tokens_details"].update(cached_tokens=6),lambda b:b["usage"].pop("prompt_cache_hit_tokens"),lambda b:b["usage"].pop("prompt_tokens_details"),lambda b:b["usage"].update(prompt_tokens_details=None),lambda b:b["usage"].update(extra_vendor_field=1),lambda b:b["choices"][0]["message"].update(reasoning_content={"text":"private"}),lambda b:b["choices"][0]["message"].update(unknown_private_field="private")]
        for change in mutations:
            bad=deepcopy(valid);change(bad)
            with self.subTest(change=change),vendor(lambda h,r:send(h,bad)) as (endpoint,calls):
                with self.assertRaises(HTTPProviderUnknown):self.provider(endpoint).generate(request)
                self.assertEqual(len(calls),1)

    def test_required_details_can_omit_optional_cached_tokens(self):
        # Official schema requires details object, not its cached_tokens member.
        request=self.request();body=self.response(request)
        body["usage"]["prompt_tokens_details"]={}
        body["choices"][0]["message"]["reasoning_content"]=None
        with vendor(lambda h,r:send(h,body)) as (endpoint,calls):
            p=self.provider(endpoint);self.assertEqual(len(p.generate(request)),1)
            o=p.transport_observation(request.provider_call_id,request.runtime_request_hash)
            self.assertEqual(o["usage"]["cachedInputTokens"],7);self.assertEqual(len(calls),1)

    def test_known_consumed_no_candidate_keeps_usage(self):
        request=self.request()
        for reason,content in [("length",None),("aborted",None),("insufficient_system_resource",None),("stop","   ")]:
            body=self.response(request);body["choices"][0]["finish_reason"]=reason
            if content is not None:body["choices"][0]["message"]["content"]=content
            with self.subTest(reason=reason),vendor(lambda h,r:send(h,body)) as (endpoint,calls):
                p=self.provider(endpoint)
                with self.assertRaises(HTTPProviderUnknown):p.generate(request)
                o=p.transport_observation(request.provider_call_id,request.runtime_request_hash)
                self.assertEqual(o["state"],"response_received");self.assertEqual(o["outputState"],"none");self.assertEqual(o["usage"]["totalTokens"],29)
                self.assertEqual(len(calls),1)

    def test_http_rejection_and_timeout_are_unknown_without_retry(self):
        request=self.request()
        for status in [400,429,500]:
            with self.subTest(status=status),vendor(lambda h,r:send(h,{"error":{"message":"private"}},status)) as (endpoint,calls):
                with self.assertRaises(HTTPProviderUnknown) as caught:self.provider(endpoint).generate(request)
                self.assertNotIn("private",str(caught.exception));self.assertEqual(len(calls),1)
        entered, release = Event(), Event()
        def slow(h,r):
            entered.set()
            release.wait(3)
            send(h,self.response(request))
        with vendor(slow) as (endpoint,calls):
            outcomes=[]
            def generate():
                try:self.provider(endpoint,timeout_seconds=.3).generate(request)
                except Exception as error:outcomes.append(error)
            worker=Thread(target=generate)
            worker.start()
            try:
                self.assertTrue(entered.wait(2),'original request did not reach local supplier')
                worker.join(2)
                self.assertFalse(worker.is_alive(),'supplier deadline did not terminate the original attempt')
                self.assertEqual(len(outcomes),1)
                self.assertIsInstance(outcomes[0],HTTPProviderUnknown)
                self.assertEqual(len(calls),1)
            finally:
                release.set()
                worker.join(2)

    def test_generic_profile_is_not_relaxed(self):
        request=self.request();body=self.response(request)
        with vendor(lambda h,r:send(h,body)) as (endpoint,calls):
            fields=dict(provider_identity=IDENTITY,endpoint=endpoint,model="deepseek-flash",credential_reference="local-test-secret-ref",max_output_tokens=1024,timeout_seconds=.3,development_loopback=True)
            p=HttpTextProvider(HttpTextConfig(**fields),resolve_secret=lambda _:SECRET,validator=self.validator,now=lambda:NOW)
            with self.assertRaises(HTTPProviderUnknown):p.generate(request)
            sent=json.loads(calls[0][2]);self.assertIn("max_completion_tokens",sent);self.assertNotIn("thinking",sent)

    def test_profile_has_no_default_remote_route_or_model(self):
        for endpoint,model,dev in [("https://another.invalid/chat/completions","deepseek-flash",False),("https://api.deepseek.com","deepseek-flash",False),("https://api.deepseek.com/chat/completions","wrong-model",False)]:
            with self.subTest(endpoint=endpoint),self.assertRaises(ValueError):self.provider(endpoint,model=model,development_loopback=dev)

