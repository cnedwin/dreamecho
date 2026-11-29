"""Exact DeepSeek local fixture authorization, without external calls."""
import unittest
from dreamecho_agent_runtime.context import CanonicalValidator
from dreamecho_agent_runtime.execution.http_server import RuntimeHTTPConfig, create_server
from dreamecho_agent_runtime.model_adapters.deepseek_text import DeepSeekHttpTextProvider
from dreamecho_agent_runtime.model_adapters.http_text import HttpTextConfig
from runtime_fixtures import ROOT, NOW
from test_http_transport import KEY, BEARER
from test_http_text_provider import IDENTITY, SECRET

class DeepSeekLoopbackServerTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls): cls.validator=CanonicalValidator(ROOT/'contracts/json-schema/dreamecho.schema.json')
    def provider(self,cls=DeepSeekHttpTextProvider,endpoint='http://127.0.0.1:1',loopback=True):
        return cls(HttpTextConfig(IDENTITY,endpoint,'deepseek-flash','fixture-ref',2048,2,development_loopback=loopback),resolve_secret=lambda _:SECRET,validator=self.validator,now=lambda:NOW)
    def config(self,mode='development-loopback',host='127.0.0.1'):
        return RuntimeHTTPConfig(host=host,port=0,mode=mode,service_bearer=BEARER,authorization_hmac_key=KEY)
    def test_explicit_loopback_deepseek_exposes_observer(self):
        from types import SimpleNamespace
        provider=self.provider()
        provider._transport(SimpleNamespace(provider_call_id="local-call",runtime_request_hash="local-hash"),{"state":"not_sent","reason":"local_test"})
        server=create_server(config=self.config(),provider=provider,validator=self.validator,now=lambda:NOW)
        try:
            self.assertIsNotNone(server.text_observer)
            self.assertTrue(server.text_observer.text_observation_supported)
            self.assertEqual(server.text_observer.transport_observation('local-call','local-hash'),{'state':'not_sent','reason':'local_test'})
        finally:server.server_close()
    def test_arbitrary_subclass_and_nonloopback_host_denied(self):
        class UnreviewedDeepSeek(DeepSeekHttpTextProvider):pass
        for provider,host in [(self.provider(UnreviewedDeepSeek),'127.0.0.1'),(self.provider(),'0.0.0.0')]:
            with self.subTest(host=host,provider=type(provider).__name__),self.assertRaisesRegex(ValueError,'development_requires_loopback_fixture'):
                create_server(config=self.config(host=host),provider=provider,validator=self.validator)
    def test_remote_deepseek_denied_in_development_and_fixture_denied_production(self):
        remote=self.provider(endpoint='https://api.deepseek.com/chat/completions',loopback=False)
        with self.assertRaisesRegex(ValueError,'development_requires_loopback_fixture'):
            create_server(config=self.config(),provider=remote,validator=self.validator)
        with self.assertRaisesRegex(ValueError,'fixture_provider_forbidden_in_production'):
            create_server(config=self.config(mode='production'),provider=self.provider(),validator=self.validator)

