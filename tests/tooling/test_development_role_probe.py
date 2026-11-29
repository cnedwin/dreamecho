from http.client import HTTPResponse
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import socket
import threading
import unittest

from scripts import dreamecho_dev


class DevelopmentRoleProbeTests(unittest.TestCase):
    def server(self):
        class Handler(BaseHTTPRequestHandler):
            def log_message(self, *_args):
                pass

            def deny(self):
                self.server.requests.append((self.command, int(self.headers.get('Content-Length', '0'))))
                if self.path == '/disconnect':
                    self.close_connection = True
                    return
                code = 'DREAMECHO_IDENTITY_FORBIDDEN' if self.path == '/forbidden' else 'DREAMECHO_SERVICE_UNAVAILABLE'
                body = json.dumps({'errorCode': code}).encode()
                self.send_response(403)
                self.send_header('Content-Length', str(len(body)))
                self.send_header('Connection', 'close')
                self.end_headers()
                self.wfile.write(body)
                self.close_connection = True

            do_POST = deny
            do_PUT = deny
            do_GET = deny

        server = ThreadingHTTPServer(('127.0.0.1', 0), Handler)
        server.requests = []
        thread = threading.Thread(target=server.serve_forever, daemon=True)
        thread.start()
        self.addCleanup(server.server_close)
        self.addCleanup(thread.join, 2)
        self.addCleanup(server.shutdown)
        return server, 'http://127.0.0.1:' + str(server.server_port)

    def test_explicit_methods_send_no_body_and_require_actual_forbidden(self):
        server, base = self.server()
        for method in ('POST', 'PUT', 'GET'):
            with self.subTest(method=method):
                dreamecho_dev.verify_role_denial(base, 'synthetic-token', '/forbidden', method=method)
        self.assertEqual(server.requests, [('POST', 0), ('PUT', 0), ('GET', 0)])

    def test_real_early_response_arrives_before_any_declared_body(self):
        server, _base = self.server()
        with socket.create_connection(server.server_address, timeout=2) as wire:
            wire.sendall((f'POST /forbidden HTTP/1.1\r\nHost: 127.0.0.1:{server.server_port}\r\n'
                          'Content-Length: 928\r\nConnection: close\r\n\r\n').encode())
            response = HTTPResponse(wire)
            response.begin()
            self.assertEqual(response.status, 403)
            self.assertEqual(json.loads(response.read())['errorCode'], 'DREAMECHO_IDENTITY_FORBIDDEN')
        self.assertEqual(server.requests, [('POST', 928)])

    def test_disconnect_is_never_accepted_as_role_denial_or_retried(self):
        server, base = self.server()
        with self.assertRaises(dreamecho_dev.VerificationTransportFailure):
            dreamecho_dev.verify_role_denial(base, 'synthetic-token', '/disconnect', method='POST')
        self.assertEqual(server.requests, [('POST', 0)])

    def test_another_finite_problem_code_is_not_a_role_denial(self):
        server, base = self.server()
        with self.assertRaises(dreamecho_dev.VerificationFailure):
            dreamecho_dev.verify_role_denial(base, 'synthetic-token', '/other', method='POST')
        self.assertEqual(server.requests, [('POST', 0)])


if __name__ == '__main__':
    unittest.main()
