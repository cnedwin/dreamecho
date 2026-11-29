"""Actual HTTP framing probes; provider callbacks must remain unentered."""
import http.client
import json
import socket
import time
import unittest

from dreamecho_agent_runtime.context import CanonicalValidator
import test_text_observation as observation_cases
from test_text_observation import HEADER, VERSION
from test_http_transport import BEARER, PATH, request_body
from test_http_text_provider import vendor
from runtime_fixtures import ROOT


class RuntimeNegotiationFramingTests(unittest.TestCase):
    def helper(self):
        helper = observation_cases.TextObservationTests()
        helper.validator = CanonicalValidator(ROOT / 'contracts/json-schema/dreamecho.schema.json')
        return helper

    def request(self, connection, raw, versions, *, authenticated=True, length=None):
        lines = [f'POST {PATH} HTTP/1.1', 'Host: localhost',
                 'Content-Type: application/json', f'Content-Length: {len(raw) if length is None else length}']
        if authenticated:
            lines.append('Authorization: Bearer ' + BEARER)
        lines += [HEADER + ': ' + value for value in versions]
        connection.sendall(('\r\n'.join(lines) + '\r\n\r\n').encode())

    def problem(self, connection, status):
        response = http.client.HTTPResponse(connection)
        response.begin()
        self.assertEqual(response.status, status)
        payload = response.read()
        self.assertLess(len(payload), 4096)
        self.assertNotIn(HEADER, dict(response.getheaders()))
        self.assertEqual(json.loads(payload)['errorCode'],
                         'DREAMECHO_IDENTITY_UNAUTHENTICATED' if status == 401 else 'DREAMECHO_REQUEST_INVALID')

    def test_authenticated_negotiation_rejection_consumes_complete_bounded_frame(self):
        for mode in ('unknown', 'duplicate', 'missing_definitions'):
            with self.subTest(mode=mode):
                helper = self.helper()
                if mode == 'missing_definitions':
                    document = json.loads((ROOT / 'contracts/json-schema/dreamecho.schema.json').read_bytes())
                    document['$defs'] = {k: v for k, v in document['$defs'].items() if not k.startswith('RuntimeText')}
                    helper.validator = CanonicalValidator.from_document(document)
                versions = [VERSION + '-unknown'] if mode == 'unknown' else [VERSION, VERSION] if mode == 'duplicate' else [VERSION]
                with vendor(helper.reply) as (endpoint, calls), helper.runtime(helper.provider(endpoint), request_timeout_seconds=.7) as server:
                    raw = json.dumps(request_body([helper.step()])).encode()
                    with socket.create_connection(('127.0.0.1', server.server_port), timeout=2) as connection:
                        self.request(connection, raw, versions)
                        connection.sendall(raw[:1])
                        connection.settimeout(.06)
                        # A rejection before the bounded frame is consumed can
                        # close while Windows is still sending the remaining body.
                        with self.assertRaises(socket.timeout, msg='negotiation rejected before reading the authenticated frame'):
                            connection.recv(1)
                        self.assertEqual(calls, [])
                        connection.sendall(raw[1:])
                        connection.settimeout(2)
                        self.problem(connection, 400)
                    self.assertEqual(calls, [])

    def test_authentication_and_body_budget_reject_without_draining_untrusted_frame(self):
        for authenticated, length, expected in ((False, 999, 401), (True, 1048577, 400)):
            with self.subTest(authenticated=authenticated, length=length):
                helper = self.helper()
                with vendor(helper.reply) as (endpoint, calls), helper.runtime(helper.provider(endpoint), request_timeout_seconds=.7) as server:
                    with socket.create_connection(('127.0.0.1', server.server_port), timeout=2) as connection:
                        self.request(connection, b'', [VERSION + '-unknown'], authenticated=authenticated, length=length)
                        connection.settimeout(.3)
                        self.problem(connection, expected)
                    self.assertEqual(calls, [])

    def test_rejected_negotiation_uses_original_body_deadline_without_purchase(self):
        helper = self.helper()
        with vendor(helper.reply) as (endpoint, calls), helper.runtime(helper.provider(endpoint), request_timeout_seconds=.12) as server:
            with socket.create_connection(('127.0.0.1', server.server_port), timeout=2) as connection:
                started = time.monotonic()
                self.request(connection, b'', [VERSION + '-unknown'], length=20)
                connection.sendall(b'{')
                connection.settimeout(.035)
                with self.assertRaises(socket.timeout):
                    connection.recv(1)
                time.sleep(.025)
                connection.sendall(b' ')
                connection.settimeout(.4)
                self.problem(connection, 400)
                elapsed = time.monotonic() - started
                self.assertGreaterEqual(elapsed, .09)
                self.assertLess(elapsed, .35)
            self.assertEqual(calls, [])


if __name__ == '__main__':
    unittest.main(verbosity=2)
