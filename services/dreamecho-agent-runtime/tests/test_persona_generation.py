import unittest
from test_persona_learning import sample
from runtime_fixtures import ROOT
from dreamecho_agent_runtime.context import CanonicalValidator, BoundaryViolation
from dreamecho_agent_runtime.model_adapters.persona_generation import build_private_result

class PersonaGenerationTests(unittest.TestCase):
    def test_binding_and_untrusted_authority(self):
        context, result = sample()
        validator = CanonicalValidator(ROOT/'contracts/json-schema/dreamecho.schema.json')
        self.assertEqual(build_private_result(validator, context, result['candidates']), result)
        candidate = dict(result['candidates'][0], observerCharacterId='forged')
        with self.assertRaises(BoundaryViolation): build_private_result(validator, context, [candidate])

    def test_payload_separates_private_candidates_from_dialogue(self):
        from dreamecho_agent_runtime.model_adapters.http_text import HttpTextProvider, _output_contract
        context, result = sample()
        validator = CanonicalValidator(ROOT/'contracts/json-schema/dreamecho.schema.json')
        provider = object.__new__(HttpTextProvider); provider._validator = validator
        from types import SimpleNamespace
        provider.config = SimpleNamespace(response_contract="legacy_v1")
        item = {'kind':'dialogue', 'speakerCharacterId':context['readScope']['observerCharacterId'],
                'text':'Hello', 'audience':context['outputAudience'], 'sourceManifest':context['sourceManifest']}
        payload = {'items':[item], 'privatePersonaCandidates':result['candidates']}
        observed = provider._payload(payload, context, context['sourceManifest'])
        self.assertEqual(list(observed), [item]); self.assertEqual(observed.private_persona_result, result)
        self.assertNotIn('privatePersonaCandidates', observed[0])
        self.assertEqual(_output_contract(context, context['sourceManifest'])['version'], 'dreamecho.world_text.persona_learning.v1')
        payload['privatePersonaCandidates'][0]['profileId'] = 'forged'
        with self.assertRaises(BoundaryViolation): provider._payload(payload, context, context['sourceManifest'])

    def test_public_relationship_validation_accepts_only_directive_audience(self):
        from dreamecho_agent_runtime.context.validation import _validate_relationships
        context, _ = sample(); _validate_relationships(context)
        context['personaLearning']['outputAudience']['observerCharacterId'] = 'forged'
        with self.assertRaises(BoundaryViolation): _validate_relationships(context)
    def test_serial_requires_negotiation_and_separates_result(self):
        from dreamecho_agent_runtime.execution.serial import ActorStep, RuntimeExecutor
        from dreamecho_agent_runtime.model_adapters.http_text import PersonaProviderResult
        from runtime_fixtures import fixture, NOW, ExplicitTestVerifier, seal
        from copy import deepcopy
        context, private = sample(); _, grants, dispatch = fixture()
        dispatch['readScope'] = deepcopy(context['readScope']); dispatch['sourceManifest'] = deepcopy(context['sourceManifest'])
        dispatch['budget']['maxOutputTokens'] = 2048
        for grant in grants: grant['sourceVersion'] = context['sourceManifest']['manifestHash']
        seal(context, dispatch)
        calls = []
        class Provider:
            identity = dispatch['providerIdentity']; development_only = True; persona_result_supported = True
            def generate(self, request):
                calls.append(1)
                item = {'kind':'dialogue', 'speakerCharacterId':context['readScope']['observerCharacterId'],
                        'text':'Hello', 'audience':context['outputAudience'], 'sourceManifest':context['sourceManifest']}
                return PersonaProviderResult([item], private)
        step = ActorStep(context, grants, dispatch, 0)
        def executor(): return RuntimeExecutor(provider=Provider(), validator=CanonicalValidator(ROOT/'contracts/json-schema/dreamecho.schema.json'), now=lambda: NOW, verifier=ExplicitTestVerifier(), development_mode=True)
        denied = executor().execute([step]); self.assertEqual(denied.status, 'rejected'); self.assertEqual(calls, [])
        accepted = executor().execute([step], persona_transport=True)
        self.assertEqual(accepted.status, 'proposed', accepted.error_code)
        self.assertEqual(accepted.private_persona_results, (private,)); self.assertEqual(len(calls), 1)
        self.assertNotIn('personaLearning', str(accepted.proposals[0].to_wire()))
    def test_same_http_call_and_budget_guard(self):
        import json
        from datetime import timedelta
        from dreamecho_agent_runtime.model_adapters.http_text import HttpTextConfig, HttpTextProvider, HTTPProviderFailure
        from dreamecho_agent_runtime.model_adapters.provider import ProviderRequest
        from runtime_fixtures import NOW
        from test_http_text_provider import vendor, send, IDENTITY, SECRET
        context, private = sample(); calls_seen = []
        item = {'kind':'dialogue', 'speakerCharacterId':context['readScope']['observerCharacterId'],
                'text':'Hello', 'audience':context['outputAudience'], 'sourceManifest':context['sourceManifest']}
        def reply(h, request):
            calls_seen.append(json.loads(request[2]))
            content = {'items':[item], 'privatePersonaCandidates':private['candidates']}
            send(h, {'id':'local','object':'chat.completion','created':1,'model':'local',
                     'choices':[{'index':0,'message':{'role':'assistant','content':json.dumps(content)},'finish_reason':'stop'}]})
        with vendor(reply) as (endpoint, requests):
            provider = HttpTextProvider(HttpTextConfig(IDENTITY,endpoint,'local','local',4096,3,development_loopback=True),
                resolve_secret=lambda _:SECRET,validator=CanonicalValidator(ROOT/'contracts/json-schema/dreamecho.schema.json'),now=lambda:NOW)
            def req(limit): return ProviderRequest(step_id='actor-0',provider_call_id='call',provider_idempotency_key='key',
                context_json=json.dumps(context),deadline_at=(NOW+timedelta(seconds=30)).isoformat().replace('+00:00','Z'),max_output_tokens=limit)
            with self.assertRaises(HTTPProviderFailure): provider.generate(req(2047))
            self.assertEqual(requests, [])
            observed = provider.generate(req(2048))
            self.assertEqual(len(requests), 1); self.assertEqual(observed.private_persona_result, private)
            self.assertEqual(calls_seen[0]['max_completion_tokens'], 2048)

