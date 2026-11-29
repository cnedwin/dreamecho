"""Local TLS transport negatives; only 127.0.0.1 is ever contacted."""
from contextlib import contextmanager
from datetime import timedelta
from http.server import BaseHTTPRequestHandler,ThreadingHTTPServer
from pathlib import Path
from threading import Thread
from unittest.mock import patch
import json
import socket
import ssl
import unittest
from dreamecho_agent_runtime.context import CanonicalValidator
from dreamecho_agent_runtime.model_adapters.http_text import HttpTextConfig,HTTPProviderUnknown
from dreamecho_agent_runtime.model_adapters.deepseek_text import DeepSeekHttpTextProvider
from dreamecho_agent_runtime.model_adapters.provider import ProviderRequest,ProviderFailure
from runtime_fixtures import ROOT,NOW,fixture

CERT=Path(__file__).parent/'fixtures/tls/synthetic-test-cert.pem'
KEY=Path(__file__).parent/'fixtures/tls/synthetic-test-key.pem'
@contextmanager
def tls_vendor():
 calls=[]
 class H(BaseHTTPRequestHandler):
  def log_message(self,*args):pass
  def do_POST(self):
   calls.append(self.path);self.rfile.read(int(self.headers.get('Content-Length','0')))
   self.send_response(302);self.send_header('Location','https://127.0.0.1:1/never-follow');self.send_header('Content-Length','0');self.end_headers()
 server=ThreadingHTTPServer(('127.0.0.1',0),H);ctx=ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER);ctx.load_cert_chain(str(CERT),str(KEY));server.socket=ctx.wrap_socket(server.socket,server_side=True)
 thread=Thread(target=server.serve_forever,kwargs={'poll_interval':.01},daemon=True);thread.start()
 try:yield server.server_port,calls
 finally:server.shutdown();server.server_close();thread.join(timeout=1)
class LiveLocalTLSNegatives(unittest.TestCase):
 @classmethod
 def setUpClass(cls):cls.validator=CanonicalValidator(ROOT/'contracts/json-schema/dreamecho.schema.json')
 def request(self):
  context,_,_=fixture();return ProviderRequest(step_id='actor-0',provider_call_id='de_providercall_'+'0'*26,provider_idempotency_key='original-provider-key-0123456789',context_json=json.dumps(context),deadline_at=(NOW+timedelta(seconds=30)).isoformat().replace('+00:00','Z'))
 def provider(self,port,host='127.0.0.1'):
  config=HttpTextConfig(provider_identity='http-text:'+'a'*64,endpoint=f'https://{host}:{port}/chat/completions',model='deepseek-flash',credential_reference='test-only',max_output_tokens=64,timeout_seconds=1,development_loopback=True)
  return DeepSeekHttpTextProvider(config,resolve_secret=lambda _: 'local-synthetic-secret',validator=self.validator,now=lambda:NOW)
 def test_untrusted_server_certificate_is_rejected_before_request(self):
  with tls_vendor() as(port,calls):
   with self.assertRaises(ProviderFailure):self.provider(port).generate(self.request())
   self.assertEqual(calls,[])
 def test_trusted_local_tls_redirect_is_not_followed(self):
  with tls_vendor() as(port,calls):
   original=ssl.create_default_context
   def local_test_context(*args,**kwargs):return original(cafile=str(CERT))
   with patch('ssl.create_default_context',side_effect=local_test_context):
    with self.assertRaises(HTTPProviderUnknown):self.provider(port).generate(self.request())
   self.assertEqual(calls,['/chat/completions'])
 def test_trusted_certificate_with_wrong_hostname_is_rejected(self):
  with tls_vendor() as(port,calls):
   original_context,original_lookup=ssl.create_default_context,socket.getaddrinfo
   def local_context(*args,**kwargs):return original_context(cafile=str(CERT))
   def local_lookup(host,port,*args,**kwargs):
    if host!='127.0.0.2':raise AssertionError('unexpected hostname')
    return original_lookup('127.0.0.1',port,*args,**kwargs)
   with patch('ssl.create_default_context',side_effect=local_context),patch('socket.getaddrinfo',side_effect=local_lookup):
    with self.assertRaises(ProviderFailure):self.provider(port,'127.0.0.2').generate(self.request())
   self.assertEqual(calls,[])
if __name__=='__main__':unittest.main()
