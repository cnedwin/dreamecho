"""Synthetic tests only: no Windows credential access and no remote connection."""
import http.client
import json
import unittest
from dataclasses import replace
from unittest.mock import patch

from dreamecho_agent_runtime.context import CanonicalValidator
from dreamecho_agent_runtime.execution.http_server import RuntimeHTTPConfig
from dreamecho_agent_runtime.model_adapters.http_text import HttpTextConfig
from runtime_fixtures import ROOT, NOW
from test_http_transport import KEY, BEARER, PATH, request_body, sign_dispatch
from test_working_input import reseal
from scripts.dreamecho_deepseek_credential import CREDENTIAL_REFERENCE
from scripts.dreamecho_deepseek_live_local import running_deepseek_local


class CredentialAssemblyTests(unittest.TestCase):
    def setUp(self):
        self.validator = CanonicalValidator(ROOT / 'contracts/json-schema/dreamecho.schema.json')
        self.config = RuntimeHTTPConfig(host='127.0.0.1', port=0, mode='development-live-loopback', service_bearer=BEARER, authorization_hmac_key=KEY)
        self.provider = HttpTextConfig(provider_identity='http-text:' + 'a' * 64, endpoint='https://api.deepseek.com/chat/completions', model='deepseek-flash', credential_reference=CREDENTIAL_REFERENCE, max_output_tokens=256, timeout_seconds=2)

    def test_disabled_and_modified_profiles_do_not_resolve(self):
        with patch('scripts.dreamecho_deepseek_live_local.resolve_secret') as resolver:
            for config, provider, enabled in [(self.config, self.provider, False), (self.config, replace(self.provider, credential_reference='other'), True), (replace(self.config, host='0.0.0.0'), self.provider, True), (self.config, replace(self.provider, endpoint='https://evil.example'), True), (self.config, replace(self.provider, model='other'), True)]:
                with self.assertRaises(ValueError):
                    with running_deepseek_local(config=config, provider_config=provider, validator=self.validator, enabled=enabled): pass
            resolver.assert_not_called()

    def test_only_admitted_dispatch_resolves_fixed_reference(self):
        body = request_body(); step = body['steps'][0]
        step['sentDispatch']['providerIdentity'] = self.provider.provider_identity
        reseal(step['contextPack'], step['currentWorkingIntent'], step['executionSourceManifest'], step['sentDispatch']); sign_dispatch(step['sentDispatch'])
        with patch('scripts.dreamecho_deepseek_credential.WindowsCredentialStore') as store, patch('http.client.HTTPSConnection', side_effect=OSError('blocked')) as outbound:
            store.return_value.read.return_value = 'synthetic-secret'
            with running_deepseek_local(config=self.config, provider_config=self.provider, validator=self.validator, enabled=True, now=lambda: NOW) as address:
                conn = http.client.HTTPConnection(address.host, address.port, timeout=5)
                conn.request('POST', PATH, b'{}', {'Content-Type':'application/json', 'Authorization':'Bearer wrong'})
                response = conn.getresponse(); response.read(); self.assertEqual(response.status, 401); conn.close()
                store.assert_not_called()
                invalid = request_body(); invalid['steps'][0]['capabilityGrants'][0]['proof'] = 'A' * 43
                conn = http.client.HTTPConnection(address.host, address.port, timeout=5)
                conn.request('POST', PATH, json.dumps(invalid).encode(), {'Content-Type':'application/json', 'Authorization':'Bearer '+BEARER, 'X-DreamEcho-Capability':'A' * 43})
                response = conn.getresponse(); self.assertEqual(json.loads(response.read())['status'], 'rejected'); conn.close()
                store.assert_not_called()
                conn = http.client.HTTPConnection(address.host, address.port, timeout=5)
                conn.request('POST', PATH, json.dumps(body).encode(), {'Content-Type':'application/json', 'Authorization':'Bearer '+BEARER, 'X-DreamEcho-Capability':step['capabilityGrants'][0]['proof']})
                response = conn.getresponse(); result = json.loads(response.read()); conn.close()
                self.assertEqual(result['status'], 'provider_failed')
                store.assert_called_once_with(); store.return_value.read.assert_called_once_with(); outbound.assert_called_once()
                self.assertNotIn('synthetic-secret', json.dumps(result))

if __name__ == '__main__': unittest.main()

