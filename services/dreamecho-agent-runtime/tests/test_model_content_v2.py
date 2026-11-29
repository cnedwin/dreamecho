"""Explicit content-only model protocol; synthetic inputs, no remote supplier."""
from copy import deepcopy
import json
import unittest
from jsonschema import Draft202012Validator
from dreamecho_agent_runtime.context import CanonicalValidator
from dreamecho_agent_runtime.model_adapters import http_text as m
from runtime_fixtures import ROOT, NOW, seal
from test_persona_learning import sample, manifest as seal_manifest
import test_http_text_provider as http_tests
from test_http_text_provider import IDENTITY, SECRET, vendor, send, wire
from datetime import timedelta
from dreamecho_agent_runtime.model_adapters.provider import ProviderRequest

class ModelContentV2Tests(unittest.TestCase):
    @classmethod
    def setUpClass(cls): cls.validator=CanonicalValidator(ROOT/'contracts/json-schema/dreamecho.schema.json')
    def provider(self, mode='content_only_v2'):
        c=m.HttpTextConfig(IDENTITY,'http://127.0.0.1:1','test-text-model-v1','test-ref',4096,2,development_loopback=True,response_contract=mode)
        return m.HttpTextProvider(c,resolve_secret=lambda _:SECRET,validator=self.validator,now=lambda:NOW)
    def test_zero_groups_schemas_are_valid_and_disallow_candidate(self):
        context,_=sample();context['publicEvidenceGroups']=[]
        for mode in ('legacy_v1','content_only_v2'):
            contract=m._output_contract(context,context['sourceManifest'],mode)
            Draft202012Validator.check_schema(contract['schema'])
            shape=contract['schema']['properties']['privatePersonaCandidates']
            self.assertEqual(shape['maxItems'],0);self.assertIs(shape['items'],False)
    def test_zero_groups_accepts_only_empty_candidate_array(self):
        context,_=sample();context['publicEvidenceGroups']=[];context['contextReceipt']['selections']=[];seal(context)
        result=self.provider()._payload({'text':'Hello.','privatePersonaCandidates':[]},context,context['sourceManifest'])
        self.assertEqual(result.private_persona_result['candidates'],[])
        with self.assertRaises(Exception):self.provider()._payload({'text':'Hello.','privatePersonaCandidates':[{'text':'x','supportingEvidence':[],'counterEvidence':[]}]},context,context['sourceManifest'])
    def test_v2_attaches_authority_and_rejects_model_authority(self):
        context,_=sample(); provider=self.provider(); manifest=context['sourceManifest'];group=context['publicEvidenceGroups'][0]
        payload={'text':'Hello, traveler.','privatePersonaCandidates':[{'text':'Visit the gate.','supportingEvidence':[group['groupId']],'counterEvidence':[]}]}
        result=provider._payload(payload,context,manifest)
        self.assertEqual(result[0],{'kind':'dialogue','speakerCharacterId':context['readScope']['observerCharacterId'],'text':'Hello, traveler.','audience':context['outputAudience'],'sourceManifest':manifest})
        candidate=result.private_persona_result['candidates'][0]
        self.assertEqual(candidate['sourceManifest'],group['sourceManifest'])
        for field in ('speakerCharacterId','audience','sourceManifest','kind'):
            bad=deepcopy(payload);bad[field]='injected'
            with self.subTest(field=field),self.assertRaises(Exception):provider._payload(bad,context,manifest)
        for field in ('sourceManifest','subjectId','facet','kind'):
            bad=deepcopy(payload);bad['privatePersonaCandidates'][0][field]='injected'
            with self.subTest(field=field),self.assertRaises(Exception):provider._payload(bad,context,manifest)
    def test_support_and_counter_use_exact_source_union(self):
        context,_=sample();g=context['publicEvidenceGroups'][0];other=deepcopy(g);other['groupId']='de_evidencegroup_'+'1'*26
        source_map={ref['sourceId']:'de_source_'+str(index+2)*26 for index,ref in enumerate(g['sourceManifest']['sources'])}
        def replace(value):
            if isinstance(value,dict):
                if value.get('sourceId') in source_map:value['sourceId']=source_map[value['sourceId']]
                for child in value.values():replace(child)
            elif isinstance(value,list):
                for child in value:replace(child)
        replace(other);seal_manifest(other['sourceManifest'])
        context['sourceManifest']['sources'].extend(deepcopy(other['sourceManifest']['sources']))
        context['sourceManifest']['sources'].sort(key=lambda ref:ref['sourceId']);seal_manifest(context['sourceManifest'])
        context['contextReceipt']['sourceManifest']=deepcopy(context['sourceManifest'])
        context['publicEvidenceGroups'].append(other);selection=deepcopy(context['contextReceipt']['selections'][0]);selection['groupId']=other['groupId'];selection['sourceRefs']=deepcopy(other['sourceManifest']['sources']);context['contextReceipt']['selections'].append(selection);seal(context)
        payload={'text':'Hello.','privatePersonaCandidates':[{'text':'Reach the gate.','supportingEvidence':[g['groupId']],'counterEvidence':[other['groupId']]}]}
        result=self.provider()._payload(payload,context,context['sourceManifest'])
        self.assertEqual(result.private_persona_result['candidates'][0]['sourceManifest'],context['sourceManifest'])
        payload['privatePersonaCandidates'][0]['counterEvidence']=[g['groupId']]
        with self.assertRaises(Exception):self.provider()._payload(payload,context,context['sourceManifest'])
    def test_evidence_contract_describes_order_and_disjoint_sets(self):
        context,_=sample();shape=m._output_contract(context,context['sourceManifest'],'content_only_v2')['schema']['properties']['privatePersonaCandidates']['items']['properties']
        for name in ('supportingEvidence','counterEvidence'):
            self.assertIn('sorted lexicographically',shape[name]['description'])
            self.assertIn('must not overlap',shape[name]['description'])
    def test_evidence_lists_fail_closed_on_unsorted_overlap_unknown_and_incomplete(self):
        context,_=sample();g=context['publicEvidenceGroups'][0];other=deepcopy(g);other['groupId']='de_evidencegroup_'+'1'*26
        context['publicEvidenceGroups'].append(other);selection=deepcopy(context['contextReceipt']['selections'][0]);selection['groupId']=other['groupId'];context['contextReceipt']['selections'].append(selection);seal(context)
        a,b=sorted((g['groupId'],other['groupId']))
        for name,support,counter in [('unsorted',[b,a],[]),('overlap',[a],[a]),('unknown',[a],['de_evidencegroup_'+'2'*26])]:
            payload={'text':'Hello.','privatePersonaCandidates':[{'text':'A goal.','supportingEvidence':support,'counterEvidence':counter}]}
            with self.subTest(name=name),self.assertRaises(Exception):self.provider()._payload(payload,context,context['sourceManifest'])
        incomplete=deepcopy(context);incomplete['publicEvidenceGroups'][0]['completeness']='incomplete';seal(incomplete)
        payload={'text':'Hello.','privatePersonaCandidates':[{'text':'A goal.','supportingEvidence':[g['groupId']],'counterEvidence':[]}]}
        with self.assertRaises(Exception):self.provider()._payload(payload,incomplete,incomplete['sourceManifest'])
    def test_actual_local_http_v2_and_relationship_no_send(self):
        context,_=sample(); payload={'text':'Hello.','privatePersonaCandidates':[]}
        def reply(h,request):
            send(h,{'id':'local','object':'chat.completion','created':1,'model':'test-text-model-v1','choices':[{'index':0,'message':{'role':'assistant','content':json.dumps(payload)},'finish_reason':'stop'}]})
        with vendor(reply) as (endpoint,calls):
            p=m.HttpTextProvider(m.HttpTextConfig(IDENTITY,endpoint,'test-text-model-v1','test-ref',4096,2,development_loopback=True,response_contract='content_only_v2'),resolve_secret=lambda _:SECRET,validator=self.validator,now=lambda:NOW)
            def req(c): return ProviderRequest(step_id='actor-0',provider_call_id='call',provider_idempotency_key='key',context_json=json.dumps(c),deadline_at=(NOW+timedelta(seconds=30)).isoformat().replace('+00:00','Z'),max_output_tokens=2048)
            result=p.generate(req(context));self.assertEqual(result[0]['text'],'Hello.');self.assertEqual(result.private_persona_result['candidates'],[])
            sent=json.loads(calls[0][2]);self.assertIn('without speaker, audience, source, or authority',sent['messages'][0]['content'])
            self.assertEqual(json.loads(sent['messages'][1]['content'])['outputContract']['version'],'dreamecho.world_text.content_only.v2')
            relationship=deepcopy(context);relationship.pop('personaLearning');relationship['relationshipLearning']={'schemaVersion':'1','policyVersion':'dreamecho.relationship_learning.public_evidence.v1','observerCharacterId':relationship['readScope']['observerCharacterId'],'governanceRevision':relationship['governanceRevision'],'allowedLayers':['l5_relationship'],'maxCandidates':1};seal(relationship)
            with self.assertRaises(m.HTTPProviderFailure):p.generate(req(relationship))
            self.assertEqual(len(calls),1)
    def test_deepseek_request_v2_uses_content_prompt_and_schema(self):
        from dreamecho_agent_runtime.model_adapters.deepseek_text import DeepSeekHttpTextProvider
        context,_=sample();config=m.HttpTextConfig(IDENTITY,'http://127.0.0.1:1','deepseek-flash','local',4096,2,development_loopback=True,response_contract='content_only_v2')
        provider=DeepSeekHttpTextProvider(config,resolve_secret=lambda _:SECRET,validator=self.validator,now=lambda:NOW)
        user={'outputContract':m._output_contract(context,context['sourceManifest'],'content_only_v2')}
        body=json.loads(provider._request_body(user,2048))
        self.assertIn('without speaker, audience, source, or authority',body['messages'][0]['content'])
        self.assertEqual(json.loads(body['messages'][1]['content']),user)
        self.assertEqual(body['max_tokens'],2048);self.assertEqual(body['thinking'],{'type':'disabled'})
    def test_unknown_protocol_cannot_enable_provider(self):
        with self.assertRaises(ValueError):self.provider('future_unreviewed')
    def test_legacy_default_wire_unchanged(self):
        request=http_tests.HTTPTextProviderTests.request(self)
        with vendor(lambda h,r:send(h,wire(request))) as(endpoint,calls):
            c=m.HttpTextConfig(IDENTITY,endpoint,'test-text-model-v1','test-ref',1024,2,development_loopback=True)
            p=m.HttpTextProvider(c,resolve_secret=lambda _:SECRET,validator=self.validator,now=lambda:NOW)
            self.assertEqual(p.generate(request)[0]['text'],'Public e\u0301 text 🌌')
            user=json.loads(json.loads(calls[0][2])['messages'][1]['content'])
            self.assertEqual(user['outputContract']['version'],'dreamecho.world_text.dialogue.v1')
            self.assertIn('speakerCharacterId',user['outputContract']['schema']['properties']['items']['items']['properties'])





