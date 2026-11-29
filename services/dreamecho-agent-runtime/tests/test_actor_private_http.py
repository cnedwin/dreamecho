"""Real loopback HTTP component test source; NOT_RUN by worker, never paid.

This is not Core authority, real PG, consent or model-quality acceptance.
"""
from datetime import timedelta
import json
import unittest

from dreamecho_agent_runtime.context import CanonicalValidator
from dreamecho_agent_runtime.execution.actor_private_planner import ActorPrivateHttpTextProvider, ActorPrivateProviderRequest
from dreamecho_agent_runtime.model_adapters.http_text import HttpTextConfig, HTTPProviderUnknown
from runtime_fixtures import ROOT, NOW
from test_working_input import working_step
from test_http_text_provider import vendor, send, IDENTITY, SECRET


class ActorPrivateHTTPTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):cls.validator=CanonicalValidator(ROOT/'contracts/json-schema/dreamecho.schema.json')

    def request(self):
        step=working_step('private')
        options=[{'optionId':'de_option_'+'0'*26,'actionId':'de_action_'+'0'*26,'targetId':'','publicInstruction':'ACKNOWLEDGE'}]
        return ActorPrivateProviderRequest('de_providercall_'+'0'*26,'actor-original-private-call','sha256:'+'b'*64,
            (NOW+timedelta(seconds=30)).isoformat().replace('+00:00','Z'),step.context_pack,step.current_working_intent,options,256)

    def provider(self,endpoint):
        config=HttpTextConfig(provider_identity=IDENTITY,endpoint=endpoint,model='actor-private-model',credential_reference='synthetic-ref',max_output_tokens=512,timeout_seconds=1,development_loopback=True)
        return ActorPrivateHttpTextProvider(config,resolve_secret=lambda _:SECRET,validator=self.validator,now=lambda:NOW)

    def reply(self,content):
        return {'id':'actor-private-synthetic-response','object':'chat.completion','created':1,'model':'actor-private-model',
            'choices':[{'index':0,'message':{'role':'assistant','content':json.dumps(content)},'finish_reason':'stop'}]}

    def test_private_provider_gets_exact_actor_context_current_input_and_finite_options(self):
        request=self.request();selection={'schemaVersion':'1','optionIds':[request.options[0]['optionId']]}
        with vendor(lambda h,r:send(h,self.reply(selection)))as(endpoint,calls):
            provider=self.provider(endpoint);self.assertEqual(provider.generate(request),selection)
            self.assertEqual(len(calls),1);payload=json.loads(calls[0][2]);prompt=json.loads(payload['messages'][1]['content'])
            self.assertEqual(prompt['privateContextPack'],request.context);self.assertEqual(prompt['currentWorkingIntent'],request.working_intent)
            self.assertEqual(prompt['allowedOptions'],request.options);self.assertEqual(payload['model'],'actor-private-model')
            self.assertEqual(provider.transport_observation(request.provider_call_id,request.runtime_request_hash)['outputState'],'complete')

    def test_actual_http_free_text_rationale_never_becomes_finite_instruction(self):
        request=self.request();content={'schemaVersion':'1','optionIds':[request.options[0]['optionId']],'reason':'private body must not cross this boundary'}
        with vendor(lambda h,r:send(h,self.reply(content)))as(endpoint,calls):
            provider=self.provider(endpoint)
            with self.assertRaises(HTTPProviderUnknown):provider.generate(request)
            self.assertEqual(len(calls),1)
            self.assertNotEqual(provider.transport_observation(request.provider_call_id,request.runtime_request_hash)['outputState'],'complete')


if __name__=='__main__':unittest.main()
