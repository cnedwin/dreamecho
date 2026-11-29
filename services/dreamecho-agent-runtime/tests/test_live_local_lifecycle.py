"""The real loopback lifecycle is local-only and never calls an outside provider."""
from contextlib import redirect_stderr,redirect_stdout
from dataclasses import replace
import http.client
import io
import json
import socket
import time
import unittest
from types import SimpleNamespace
from threading import Event, Thread
from unittest.mock import patch
from dreamecho_agent_runtime.context import CanonicalValidator
from dreamecho_agent_runtime.execution.http_server import RuntimeHTTPConfig
from dreamecho_agent_runtime.model_adapters.http_text import HttpTextConfig
from runtime_fixtures import ROOT,NOW
from test_http_transport import KEY,BEARER,PATH,request_body,sign_dispatch
from test_working_input import reseal

class LiveLocalLifecycle(unittest.TestCase):
 @classmethod
 def setUpClass(cls):cls.validator=CanonicalValidator(ROOT/'contracts/json-schema/dreamecho.schema.json')
 def config(self):return RuntimeHTTPConfig(host='127.0.0.1',port=0,mode='development-live-loopback',service_bearer=BEARER,authorization_hmac_key=KEY)
 def provider_config(self):return HttpTextConfig(provider_identity='http-text:'+'a'*64,endpoint='https://api.deepseek.com/chat/completions',model='deepseek-flash',credential_reference='caller-reference',max_output_tokens=256,timeout_seconds=2)
 def test_explicit_start_and_stop_do_not_resolve_or_print_secret(self):
  from dreamecho_agent_runtime.execution.live_local import running_live_local_server
  secret='synthetic-never-print-me';calls=[];output=io.StringIO();errors=io.StringIO()
  with redirect_stdout(output),redirect_stderr(errors):
   with running_live_local_server(config=self.config(),provider_config=self.provider_config(),resolve_secret=lambda ref:calls.append(ref) or secret,validator=self.validator,enabled=True) as handle:
    self.assertEqual(handle.host,'127.0.0.1');self.assertGreater(handle.port,0);self.assertTrue(handle.running);port=handle.port
    conn=http.client.HTTPConnection(handle.host,port,timeout=2);conn.request('POST',PATH,b'{}',{'Content-Type':'application/json','Authorization':'Bearer wrong'});response=conn.getresponse();response.read();self.assertEqual(response.status,401);conn.close()
    self.assertNotIn(secret,repr(handle));self.assertEqual(calls,[])
  self.assertFalse(handle.running)
  with socket.socket() as client:
   client.settimeout(1);self.assertNotEqual(client.connect_ex(('127.0.0.1',port)),0)
  self.assertNotIn(secret,output.getvalue()+errors.getvalue());self.assertEqual(calls,[])
 def test_disabled_or_missing_resolver_fails_without_network(self):
  from dreamecho_agent_runtime.execution.live_local import running_live_local_server
  for enabled,resolver in [(False,lambda _: 'x'),(True,None)]:
   with self.assertRaises(ValueError):
    with running_live_local_server(config=self.config(),provider_config=self.provider_config(),resolve_secret=resolver,validator=self.validator,enabled=enabled):pass
 def test_caller_exception_closes_the_listener(self):
  from dreamecho_agent_runtime.execution.live_local import running_live_local_server
  with self.assertRaisesRegex(RuntimeError,'caller stopped'):
   with running_live_local_server(config=self.config(),provider_config=self.provider_config(),resolve_secret=lambda _: 'synthetic-secret',validator=self.validator,enabled=True) as handle:
    port=handle.port
    raise RuntimeError('caller stopped')
  with socket.socket() as client:
   client.settimeout(1);self.assertNotEqual(client.connect_ex(('127.0.0.1',port)),0)
 def test_stopped_listener_fences_admitted_handler_before_resolver_or_send(self):
  from dreamecho_agent_runtime.execution.live_local import running_live_local_server
  from dreamecho_agent_runtime.execution.serial import RuntimeExecutor
  from dreamecho_agent_runtime.model_adapters.deepseek_text import DeepSeekHttpTextProvider
  entered,resume=Event(),Event();resolved=[];response=[];original=RuntimeExecutor.execute
  def pause(executor,steps):entered.set();resume.wait(5);return original(executor,steps)
  def invoke_actual_boundary(provider,request):return provider._call(request,b'{}',{}, {},time.monotonic()+5,Event())
  body=request_body();step=body['steps'][0];step['sentDispatch']['providerIdentity']='http-text:'+'a'*64
  reseal(step['contextPack'],step['currentWorkingIntent'],step['executionSourceManifest'],step['sentDispatch']);sign_dispatch(step['sentDispatch'])
  def post(port):
   conn=http.client.HTTPConnection('127.0.0.1',port,timeout=5)
   try:
    conn.request('POST',PATH,json.dumps(body).encode(),{'Content-Type':'application/json','Authorization':'Bearer '+BEARER,'X-DreamEcho-Capability':step['capabilityGrants'][0]['proof']});r=conn.getresponse();response.append(json.loads(r.read()))
   finally:conn.close()
  with patch.object(RuntimeExecutor,'execute',pause),patch.object(DeepSeekHttpTextProvider,'generate',invoke_actual_boundary),patch('http.client.HTTPSConnection',side_effect=AssertionError('remote network forbidden')) as outbound:
   with running_live_local_server(config=self.config(),provider_config=self.provider_config(),resolve_secret=lambda ref:resolved.append(ref) or 'synthetic-secret',validator=self.validator,enabled=True,now=lambda:NOW) as handle:
    worker=Thread(target=post,args=(handle.port,));worker.start();self.assertTrue(entered.wait(3))
   resume.set();worker.join(5);self.assertFalse(worker.is_alive())
   self.assertEqual(len(response),1);self.assertEqual(response[0]['status'],'provider_failed')
   self.assertEqual(resolved,[]);outbound.assert_not_called()
   self.assertNotIn('synthetic-secret',json.dumps(response))
 def test_closed_gate_reports_not_sent_with_original_identity(self):
  from dreamecho_agent_runtime.execution.live_local import create_live_local_server
  from dreamecho_agent_runtime.model_adapters.http_text import HTTPProviderFailure
  resolved=[];server=create_live_local_server(config=self.config(),provider_config=self.provider_config(),resolve_secret=lambda ref:resolved.append(ref) or 'synthetic-secret',validator=self.validator,enabled=True)
  provider=server.text_observer._provider;server.server_close()
  request=SimpleNamespace(provider_call_id='de_providercall_'+'0'*26,runtime_request_hash='sha256:'+'a'*64)
  with patch('http.client.HTTPSConnection',side_effect=AssertionError('remote network forbidden')) as outbound:
   with self.assertRaises(HTTPProviderFailure):provider._call(request,b'{}',{}, {},time.monotonic()+5,Event())
   outbound.assert_not_called()
  observation=provider.transport_observation(request.provider_call_id,request.runtime_request_hash)
  self.assertEqual(observation['state'],'not_sent');self.assertEqual(observation['reason'],'configuration_unavailable');self.assertEqual(resolved,[])
 def test_slow_already_admitted_resolver_never_holds_shutdown_lock(self):
  from dreamecho_agent_runtime.execution.live_local import create_live_local_server
  entered,release=Event(),Event();resolutions=[];errors=[]
  def slow(ref):resolutions.append(ref);entered.set();release.wait(5);return 'synthetic-secret'
  server=create_live_local_server(config=self.config(),provider_config=self.provider_config(),resolve_secret=slow,validator=self.validator,enabled=True);provider=server.text_observer._provider
  request=SimpleNamespace(provider_call_id='de_providercall_'+'1'*26,runtime_request_hash='sha256:'+'b'*64)
  def call():
   try:provider._call(request,b'{}',{}, {},time.monotonic()+5,Event())
   except BaseException as exc:errors.append(type(exc).__name__)
  with patch('http.client.HTTPSConnection',side_effect=AssertionError('remote network forbidden')) as outbound:
   worker=Thread(target=call);worker.start();self.assertTrue(entered.wait(3));before=time.monotonic();server.server_close();self.assertLess(time.monotonic()-before,1);release.set();worker.join(5);self.assertFalse(worker.is_alive());self.assertEqual(resolutions,['caller-reference']);self.assertEqual(len(errors),1)
   self.assertNotIn('synthetic-secret',str(errors));outbound.assert_called_once()
 def test_claim_before_shutdown_may_send_after_stop_and_preserves_unknown(self):
  from dreamecho_agent_runtime.execution.live_local import create_live_local_server
  from dreamecho_agent_runtime.model_adapters.http_text import HTTPProviderUnknown
  claimed,release=Event(),Event();calls=[];errors=[]
  class LocalSocket:
   def settimeout(self,value):pass
  class LocalConnection:
   def __init__(self,*args,**kwargs):self.sock=LocalSocket()
   def connect(self):pass
   def request(self,method,path,body,headers):
    calls.append((method,path));raise OSError('simulated loss after send boundary')
   def close(self):pass
  def resolver(_):claimed.set();release.wait(5);return 'synthetic-secret'
  server=create_live_local_server(config=self.config(),provider_config=self.provider_config(),resolve_secret=resolver,validator=self.validator,enabled=True);provider=server.text_observer._provider
  request=SimpleNamespace(provider_call_id='de_providercall_'+'2'*26,provider_idempotency_key='original-operation-key-123',runtime_request_hash='sha256:'+'c'*64)
  def call():
   try:provider._call(request,b'{}',{}, {},time.monotonic()+5,Event())
   except BaseException as exc:errors.append(exc)
  with patch('http.client.HTTPSConnection',LocalConnection):
   worker=Thread(target=call);worker.start();self.assertTrue(claimed.wait(3));self.assertEqual(calls,[]);server.server_close();release.set();worker.join(5)
  self.assertFalse(worker.is_alive());self.assertEqual(len(calls),1);self.assertEqual(len(errors),1);self.assertIsInstance(errors[0],HTTPProviderUnknown)
  observation=provider.transport_observation(request.provider_call_id,request.runtime_request_hash)
  self.assertEqual(observation['state'],'unknown');self.assertEqual(observation['reason'],'transport_error');self.assertNotIn('synthetic-secret',str(observation))
if __name__=='__main__':unittest.main()
