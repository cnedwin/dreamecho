"""Local-only live assembly guards; no remote network or supplier credentials."""
import http.client
from dataclasses import replace
from threading import Thread
import unittest
from unittest.mock import patch
from dreamecho_agent_runtime.context import CanonicalValidator
from dreamecho_agent_runtime.execution.http_server import RuntimeHTTPConfig,_validate_config
from dreamecho_agent_runtime.model_adapters.http_text import HttpTextConfig
from dreamecho_agent_runtime.model_adapters.provider import DeterministicFixtureProvider
from runtime_fixtures import ROOT,NOW
from test_http_transport import KEY,BEARER,PATH,request_body
import json

class LiveLocalAssemblyTests(unittest.TestCase):
 @classmethod
 def setUpClass(cls): cls.validator=CanonicalValidator(ROOT/'contracts/json-schema/dreamecho.schema.json')
 def config(self,**changes):return replace(RuntimeHTTPConfig(host='127.0.0.1',port=0,mode='development-live-loopback',service_bearer=BEARER,authorization_hmac_key=KEY),**changes)
 def provider_config(self,**changes):return replace(HttpTextConfig(provider_identity='http-text:'+'a'*64,endpoint='https://api.deepseek.com/chat/completions',model='deepseek-flash',credential_reference='local-test-reference',max_output_tokens=256,timeout_seconds=2),**changes)
 def test_launcher_requires_explicit_consent_and_exact_safe_configuration(self):
  from dreamecho_agent_runtime.execution.live_local import create_live_local_server
  kw=dict(config=self.config(),provider_config=self.provider_config(),resolve_secret=lambda _: 'not-a-real-secret',validator=self.validator)
  with self.assertRaises(ValueError):create_live_local_server(**kw)
  for c in [self.config(host='0.0.0.0'),self.config(host='localhost'),self.config(mode='production'),self.config(tls_key_file='anything')]:
   with self.assertRaises(ValueError):create_live_local_server(**{**kw,'config':c,'enabled':True})
  for p in [self.provider_config(endpoint='http://api.deepseek.com/chat/completions'),self.provider_config(endpoint='https://evil.example/chat/completions'),self.provider_config(endpoint='https://api.deepseek.com/v1/chat/completions'),self.provider_config(endpoint='https://api.deepseek.com/chat/completions?x=1'),self.provider_config(model='other-model'),self.provider_config(development_loopback=True)]:
   with self.assertRaises(ValueError):create_live_local_server(**{**kw,'provider_config':p,'enabled':True})
  with self.assertRaises(ValueError):_validate_config(self.config(),DeterministicFixtureProvider())
 def test_actual_loopback_requires_bearer_and_does_not_resolve_secret_without_authorized_dispatch(self):
  from dreamecho_agent_runtime.execution.live_local import create_live_local_server
  calls=[];server=create_live_local_server(config=self.config(),provider_config=self.provider_config(),resolve_secret=lambda ref:calls.append(ref) or 'synthetic-secret',validator=self.validator,enabled=True,now=lambda:NOW)
  thread=Thread(target=server.serve_forever,kwargs={'poll_interval':.01},daemon=True);thread.start()
  try:
   c=http.client.HTTPConnection('127.0.0.1',server.server_port,timeout=2);c.request('POST',PATH,b'{}',{'Content-Type':'application/json','Authorization':'Bearer wrong'});r=c.getresponse();r.read();self.assertEqual(r.status,401);c.close()
   c=http.client.HTTPConnection('127.0.0.1',server.server_port,timeout=2);c.request('POST',PATH,b'{}',{'Content-Type':'application/json','Authorization':'Bearer '+BEARER});r=c.getresponse();r.read();self.assertEqual(r.status,400);c.close()
   body=request_body();body['steps'][0]['capabilityGrants'][0]['proof']='A'*43
   c=http.client.HTTPConnection('127.0.0.1',server.server_port,timeout=2);c.request('POST',PATH,json.dumps(body).encode(),{'Content-Type':'application/json','Authorization':'Bearer '+BEARER,'X-DreamEcho-Capability':'A'*43});r=c.getresponse();result=json.loads(r.read());self.assertEqual(r.status,200);self.assertEqual(result['status'],'rejected');self.assertEqual(result['attemptedProviderCallIds'],[]);c.close();self.assertEqual(calls,[])
  finally:server.shutdown();server.server_close();thread.join(timeout=1)
 def test_original_modes_still_reject_live_provider_without_mtls(self):
  from dreamecho_agent_runtime.model_adapters.deepseek_text import DeepSeekHttpTextProvider
  provider=DeepSeekHttpTextProvider(self.provider_config(),resolve_secret=lambda _: 'synthetic-secret',validator=self.validator)
  for mode in ['production','development-loopback']:
   with self.assertRaises(ValueError):_validate_config(self.config(mode=mode),provider)

if __name__=='__main__':unittest.main()
