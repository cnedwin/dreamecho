"""Actual independent PUBLIC-model HTTP component source, NOT_RUN.

Synthetic Core-issued contexts are not DB authorization or consent evidence.
No paid provider is contacted. Root runs this after installing canonical defs.
"""
from copy import deepcopy
from dataclasses import replace
from datetime import timedelta
import json
import unittest

from dreamecho_agent_runtime.context import CanonicalValidator
from dreamecho_agent_runtime.context.validation import context_hash
from dreamecho_agent_runtime.execution.actor_public_declassification import ActorPublicHttpTextProvider, ActorPublicProviderRequest
from dreamecho_agent_runtime.model_adapters.http_text import HttpTextConfig, HTTPProviderFailure, HTTPProviderUnknown
from runtime_fixtures import ROOT, NOW
from test_working_input import working_step, jcs_hash
from test_http_text_provider import vendor, send, IDENTITY, SECRET


def manifest(sources, governance):
    body={'sources':sorted(deepcopy(sources),key=lambda s:s['sourceId']),'governanceRevision':deepcopy(governance)}
    body['manifestHash']=jcs_hash(body)
    return body


class ActorPublicHTTPTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):cls.validator=CanonicalValidator(ROOT/'contracts/json-schema/dreamecho.schema.json')

    def request(self):
        step=working_step('public');context=deepcopy(step.context_pack);working=deepcopy(step.current_working_intent)
        certificate={'schemaVersion':'1','certificateId':'de_publiccert_'+'0'*26,
            'actorCharacterId':context['readScope']['observerCharacterId'],'sceneId':context['outputAudience']['sceneId'],
            'worldRevision':context['worldPerception']['worldRevision'],'outputAudience':'PUBLIC',
            'instructions':[{'actionId':'de_action_'+'0'*26,'targetId':'','instruction':'ACKNOWLEDGE'}]}
        ref={'sourceId':'de_source_'+'3'*26,'sourceRevision':1,'contentHash':jcs_hash(certificate),'governanceRevision':deepcopy(context['governanceRevision'])}
        context['worldPerception']['sourceManifest']=manifest(context['worldPerception']['sourceManifest']['sources']+[ref],context['governanceRevision'])
        context['sourceManifest']=manifest(context['sourceManifest']['sources']+[ref],context['governanceRevision'])
        context['contextReceipt']['sourceManifest']=deepcopy(context['sourceManifest'])
        context['contextReceipt']['contextHash']=context_hash(context)
        execution=manifest(context['sourceManifest']['sources']+[working['source']],context['governanceRevision'])
        return ActorPublicProviderRequest('de_providercall_'+'1'*26,'actor-original-public-call','sha256:'+'c'*64,
            (NOW+timedelta(seconds=30)).isoformat().replace('+00:00','Z'),json.dumps(context),json.dumps(execution),json.dumps(working),json.dumps(certificate),256)

    def provider(self,endpoint):
        config=HttpTextConfig(provider_identity=IDENTITY,endpoint=endpoint,model='actor-public-model',credential_reference='synthetic-ref',max_output_tokens=512,timeout_seconds=1,development_loopback=True)
        return ActorPublicHttpTextProvider(config,resolve_secret=lambda _:SECRET,validator=self.validator,now=lambda:NOW)

    def reply(self,request,change=lambda item:None):
        context=json.loads(request.context_json)
        item={'kind':'dialogue','speakerCharacterId':context['readScope']['observerCharacterId'],'text':'公开回应 / Public response',
            'audience':context['outputAudience'],'sourceManifest':json.loads(request.execution_manifest_json)}
        change(item)
        return {'id':'actor-public-synthetic-response','object':'chat.completion','created':1,'model':'actor-public-model',
            'choices':[{'index':0,'message':{'role':'assistant','content':json.dumps({'items':[item]})},'finish_reason':'stop'}]}

    def test_public_model_gets_only_fresh_public_context_and_finite_certificate(self):
        request=self.request()
        with vendor(lambda h,r:send(h,self.reply(request)))as(endpoint,calls):
            provider=self.provider(endpoint);items=provider.generate(request)
            self.assertEqual(len(calls),1);headers=calls[0][1];payload=json.loads(calls[0][2]);prompt=json.loads(payload['messages'][1]['content'])
            self.assertEqual(set(prompt),{'contextPack','currentWorkingIntent','contributionManifest','publicInstructionCertificate','outputContract'})
            self.assertEqual(prompt['contextPack'],json.loads(request.context_json))
            self.assertEqual(prompt['publicInstructionCertificate'],json.loads(request.public_certificate_json))
            self.assertEqual(prompt['contributionManifest'],json.loads(request.execution_manifest_json))
            self.assertEqual(payload['model'],'actor-public-model');self.assertEqual(headers['X-DreamEcho-Provider-Call-Id'],request.provider_call_id)
            self.assertEqual(headers['Idempotency-Key'],request.provider_idempotency_key)
            self.assertEqual(items[0]['text'],'公开回应 / Public response')
            self.assertEqual(provider.transport_observation(request.provider_call_id,request.runtime_request_hash)['outputState'],'complete')

    def test_private_parent_manifest_and_private_body_permission_are_refused_before_network(self):
        for mode in ('private_parent','private_permission','private_certificate_field'):
            with self.subTest(mode=mode):
                request=self.request();context=json.loads(request.context_json);working=json.loads(request.working_intent_json)
                execution=json.loads(request.execution_manifest_json);certificate=json.loads(request.public_certificate_json)
                if mode=='private_parent':
                    extra=deepcopy(execution['sources'][0]);extra['sourceId']='de_source_'+'8'*26
                    execution=manifest(execution['sources']+[extra],execution['governanceRevision'])
                elif mode=='private_permission':
                    context['readScope']['permissions'].append('private_body.read');working['readScope']=deepcopy(context['readScope'])
                    context['contextReceipt']['contextHash']=context_hash(context)
                else:certificate['privatePlanHash']='sha256:'+'d'*64
                request=replace(request,context_json=json.dumps(context),working_intent_json=json.dumps(working),execution_manifest_json=json.dumps(execution),public_certificate_json=json.dumps(certificate))
                with vendor(lambda h,r:send(h,self.reply(request)))as(endpoint,calls):
                    provider=self.provider(endpoint)
                    with self.assertRaises(HTTPProviderFailure):provider.generate(request)
                    self.assertEqual(calls,[])
                    self.assertEqual(provider.transport_observation(request.provider_call_id,request.runtime_request_hash)['state'],'not_sent')

    def test_actual_public_response_cannot_cross_speaker_boundary(self):
        request=self.request()
        with vendor(lambda h,r:send(h,self.reply(request,lambda item:item.update(speakerCharacterId='de_character_'+'9'*26))))as(endpoint,calls):
            provider=self.provider(endpoint)
            with self.assertRaises(HTTPProviderUnknown):provider.generate(request)
            self.assertEqual(len(calls),1)
            self.assertNotEqual(provider.transport_observation(request.provider_call_id,request.runtime_request_hash)['outputState'],'complete')


if __name__=='__main__':unittest.main()
