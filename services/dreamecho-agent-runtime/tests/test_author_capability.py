"""Synthetic v2 protocol and loopback only; no DB, real model or paid call."""
from contextlib import contextmanager
from copy import deepcopy
from datetime import timedelta
import http.client
import json
import socket
from threading import Thread
import unittest
from unittest.mock import patch

from author_runtime_fixtures import KEY, BEARER, IDENTITY, CONFIG, RECIPE, request, seal, raw, digest
from runtime_fixtures import ROOT, NOW
from test_http_text_provider import vendor, send
from dreamecho_agent_runtime.context import CanonicalValidator
from dreamecho_agent_runtime.execution.author_capability import (
    AUTHOR_CAPABILITY_PATH, AuthorCapabilityHTTPConfig, AuthorCapabilityHttpTextProvider,
    create_author_capability_server,
)
from dreamecho_agent_runtime.model_adapters.http_text import HttpTextConfig

MODEL = 'test-author-text-model-v1'
HASH = 'sha256:' + 'a' * 64

def timestamp(delta):
    return (NOW + timedelta(seconds=delta)).isoformat().replace('+00:00', 'Z')

def synthetic_request():
    value = request(suffix='2')
    auth, task = value['authorization'], value['task']
    model = lambda n: {'logicalModelKey':'model_'+str(n), 'providerIdentity':IDENTITY,
        'providerProfileKey':'profile_'+str(n), 'providerModelKey':MODEL,
        'deploymentId':'de_deployment_'+str(n)*26, 'deploymentRevision':1,
        'configurationHash':HASH, 'physicalBindingHash':HASH, 'upperBoundMinor':100,
        'supplierCurrency':'USD', 'minorExponent':2, 'outputRightsEvidenceHash':HASH,
        'validUntil':timestamp(3600)}
    plan = {'schemaVersion':'2', 'quoteId':'de_perfquote_'+'1'*26, 'quoteContentHash':HASH,
        'ownerScopeHash':auth['anchor']['ownerScopeHash'], 'inputHash':task['inputHash'],
        'capability':'ugc_text', 'requiredRole':'AUTHOR', 'policyHash':HASH,
        'circuitPolicy':{'key':'author_text','capability':'ugc_text','primaryModelKey':'model_1',
            'backupModelKeys':['model_2'],'knownFailureMaxAttempts':2,'failureThreshold':2,
            'failureWindowSeconds':60,'cooldownSeconds':30,'halfOpenLeaseSeconds':20,
            'retryBackoffMs':0,'operationDeadlineMs':300000},
        'userChargeUnits':'10','pool':{'currency':'USD','minorExponent':2,'upperBoundMinor':300,
            'maxUnknownLiabilityMinor':200,'normalCallLimit':2,'extraCallLimit':1,
            'explicitBackupConsent':True,'noAdditionalUserCharge':True,
            'readOnlyPollCallLimit':0,'readOnlyPollUpperBoundMinor':0},
        'models':[model(1),model(2)], 'knownFailureMaxAttempts':2, 'retryBackoffMs':0,
        'deadlineAt':timestamp(300),'validUntil':timestamp(3600)}
    first={'operationId':auth['anchor']['operationId'],'taskId':auth['taskId'],
        'attemptId':'de_routeattempt_'+'1'*26,'dispatchId':'de_dispatch_'+'1'*26,
        'providerCallId':'de_providercall_'+'1'*26,'providerIdempotencyKey':'synthetic-first-call-identity',
        'providerIdentity':IDENTITY,'requestHash':HASH,'authorizedAt':timestamp(-1)}
    auth.update({'schemaVersion':'2','kind':'dreamecho.author_capability.text_consumption.v2',
        'audience':'dreamecho-author-capability-runtime','adapterKey':'dreamecho_author_capability_text_v2',
        'adapterVersion':'2','planHash':digest(plan),'firstDispatchHash':digest(first),'modelIndex':1,
        'providerProfileKey':'profile_2','providerModelKey':MODEL,'providerConfigurationHash':HASH,
        'deploymentId':'de_deployment_'+'2'*26,'deploymentRevision':1,'physicalBindingHash':HASH,
        'claimId':'de_claim_'+'1'*26,'leaseEpoch':1,'attemptNumber':2,'budgetKind':'extra',
        'budgetVersion':digest(plan)})
    value.update({'schemaVersion':'2','procurementPlan':plan,'firstDispatch':first})
    return seal(value)

def synthetic_binding():
    return {'deploymentId':'de_deployment_'+'2'*26,'deploymentRevision':1,
        'physicalBindingHash':HASH,'providerConfigurationHash':HASH,'providerProfileKey':'profile_2'}

class AuthorCapabilityTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.validator=CanonicalValidator(ROOT/'contracts/json-schema/dreamecho.schema.json')

    @contextmanager
    def runtime(self, endpoint):
        provider=AuthorCapabilityHttpTextProvider(HttpTextConfig(provider_identity=IDENTITY,endpoint=endpoint,
            model=MODEL,credential_reference='synthetic-only',max_output_tokens=256,timeout_seconds=2,
            development_loopback=True),resolve_secret=lambda _: 'synthetic-vendor-key',validator=self.validator,now=lambda:NOW)
        server=create_author_capability_server(config=AuthorCapabilityHTTPConfig(port=0,mode='development-loopback',
            service_bearer=BEARER,authorization_hmac_key=KEY),provider=provider,validator=self.validator,
            configuration_hash=CONFIG,recipe_key='dreamecho_author_http_text_v1',recipe_version=RECIPE,
            binding=synthetic_binding(),now=lambda:NOW)
        thread=Thread(target=server.serve_forever,kwargs={'poll_interval':.01},daemon=True);thread.start()
        try: yield server
        finally: server.shutdown();server.server_close();thread.join(timeout=2)

    @contextmanager
    def only_loopback(self):
        connect=socket.create_connection
        def guarded(address,*args,**kwargs):
            if address[0] not in ('127.0.0.1','::1'):raise AssertionError('non-loopback connection blocked')
            return connect(address,*args,**kwargs)
        with patch('socket.create_connection',side_effect=guarded):yield

    def post(self,server,value,versions=('author-capability-v2',)):
        conn=http.client.HTTPConnection('127.0.0.1',server.server_port,timeout=3)
        try:
            body=raw(value)
            conn.putrequest('POST',AUTHOR_CAPABILITY_PATH)
            conn.putheader('Content-Type','application/json')
            conn.putheader('Authorization','Bearer '+BEARER)
            conn.putheader('Content-Length',str(len(body)))
            for version in versions:conn.putheader('X-DreamEcho-Runtime-Result',version)
            conn.endheaders(body)
            response=conn.getresponse();return response.status,json.loads(response.read())
        finally:conn.close()

    def reply(self,handler,request_record):
        request_body=json.loads(request_record[2]);self.assertEqual(request_body['model'],MODEL)
        send(handler,{'id':'synthetic-author-v2','object':'chat.completion','created':1,'model':MODEL,
            'choices':[{'index':0,'message':{'role':'assistant','content':json.dumps({'kind':'text','text':'Synthetic candidate.'}),'refusal':None,'annotations':[]},'logprobs':None,'finish_reason':'stop'}],
            'usage':{'prompt_tokens':12,'completion_tokens':4,'total_tokens':16,
                'prompt_tokens_details':{'cached_tokens':0,'audio_tokens':0},
                'completion_tokens_details':{'reasoning_tokens':0,'audio_tokens':0}},'service_tier':'default'})

    def test_signed_request_produces_one_candidate_and_replay_never_calls_vendor_again(self):
        value=synthetic_request();self.validator.validate('AuthorCapabilityTextExecutionRequestV2',value)
        with self.only_loopback(),vendor(self.reply) as (endpoint,calls),self.runtime(endpoint) as server:
            status,result=self.post(server,value);self.assertEqual(status,200);self.assertEqual(result['status'],'proposed')
            self.validator.validate('AuthorCapabilityTextExecutionResultV2',result)
            self.assertEqual(result['candidate'],{'kind':'text','text':'Synthetic candidate.'})
            self.assertEqual(result['candidateHash'],digest(result['candidate']));self.assertEqual(len(calls),1)
            self.assertEqual(self.post(server,value)[0],409);self.assertEqual(len(calls),1)

    def test_result_header_required_exactly_once_before_dispatch_consumption(self):
        value=synthetic_request()
        with self.only_loopback(),vendor(self.reply) as (endpoint,calls),self.runtime(endpoint) as server:
            for versions in ((), ('wrong',), ('author-capability-v2','author-capability-v2'),
                             ('author-capability-v2, author-capability-v2',)):
                with self.subTest(versions=versions):
                    self.assertEqual(self.post(server,value,versions)[0],400)
                    self.assertEqual(calls,[])
            self.assertEqual(self.post(server,value)[0],200)
            self.assertEqual(len(calls),1)
            self.assertEqual(self.post(server,value)[0],409)
            self.assertEqual(len(calls),1)

    def test_signed_tampering_of_plan_first_or_binding_rejected_before_vendor(self):
        with self.only_loopback(),vendor(self.reply) as (endpoint,calls),self.runtime(endpoint) as server:
            for mutate in (lambda v:v['procurementPlan']['pool'].update(upperBoundMinor=301),
                           lambda v:v['firstDispatch'].update(requestHash='sha256:'+'b'*64),
                           lambda v:v['authorization'].update(physicalBindingHash='sha256:'+'b'*64)):
                value=synthetic_request();mutate(value);seal(value)
                self.validator.validate('AuthorCapabilityTextExecutionRequestV2',value)
                status,_=self.post(server,value);self.assertIn(status,(400,403));self.assertEqual(calls,[])

if __name__=='__main__':unittest.main()
