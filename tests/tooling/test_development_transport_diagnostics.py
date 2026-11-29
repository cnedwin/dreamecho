import json
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import threading
import unittest

from scripts import dreamecho_dev


class DevelopmentTransportDiagnosticsTests(unittest.TestCase):
    def server(self, mode):
        class Handler(BaseHTTPRequestHandler):
            def log_message(self, *_args):
                pass

            def do_POST(self):
                self.server.requests += 1
                self.rfile.read(int(self.headers.get('Content-Length', '0')))
                # A real peer close before headers leaves the outcome unknown.
                self.close_connection = True

            def do_GET(self):
                self.server.requests += 1
                if self.server.mode == 'disconnect':
                    self.close_connection = True
                    return
                self.send_response(200)
                self.send_header('Content-Length', '4096')
                self.end_headers()
                self.wfile.write(b'partial private bootstrap')
                self.wfile.flush()
                self.close_connection = True

        server = ThreadingHTTPServer(('127.0.0.1', 0), Handler)
        server.requests = 0
        server.mode = mode
        thread = threading.Thread(target=server.serve_forever, daemon=True)
        thread.start()
        self.addCleanup(server.server_close)
        self.addCleanup(thread.join, 2)
        self.addCleanup(server.shutdown)
        return server, 'http://127.0.0.1:' + str(server.server_port)

    def test_real_post_disconnect_records_only_metadata_and_never_retries(self):
        server, base = self.server('disconnect')
        try:
            dreamecho_dev.api_call(base, 'private-token', '/api/diagnostic?private-query',
                                   {'text': 'private-body'}, 'private-key')
        except Exception as error:
            metadata = {key: getattr(error, key, None)
                        for key in ('method', 'path', 'marker', 'transport_class')}
            self.assertEqual(metadata, {'method': 'POST', 'path': '/api/diagnostic',
                                       'marker': 'api', 'transport_class': 'RemoteDisconnected'})
            self.assertNotIn('private', json.dumps(vars(error)) + str(error))
        else:
            self.fail('The disconnected request must fail without replaying it')
        self.assertEqual(server.requests, 1)

    def test_real_truncated_api_body_records_read_boundary_without_body(self):
        server, base = self.server('partial')
        try:
            dreamecho_dev.api_call(base, 'private-token', '/api/read')
        except Exception as error:
            self.assertEqual(getattr(error, 'method', None), 'GET')
            self.assertEqual(getattr(error, 'path', None), '/api/read')
            self.assertEqual(getattr(error, 'marker', None), 'api')
            self.assertEqual(getattr(error, 'transport_class', None), 'IncompleteRead')
            self.assertNotIn('private', json.dumps(vars(error)) + str(error))
        else:
            self.fail('The truncated bootstrap must fail')
        self.assertEqual(server.requests, 1)

    def test_real_bootstrap_disconnect_preserves_each_fixed_marker(self):
        server, base = self.server('disconnect')
        for read, marker in ((dreamecho_dev.read_bootstrap, 'player-bootstrap'),
                             (dreamecho_dev.read_studio_bootstrap, 'studio-bootstrap')):
            with self.subTest(marker=marker):
                try:
                    read(base)
                except Exception as error:
                    self.assertEqual(getattr(error, 'method', None), 'GET')
                    self.assertEqual(getattr(error, 'path', None), '/')
                    self.assertEqual(getattr(error, 'marker', None), marker)
                    self.assertEqual(getattr(error, 'transport_class', None), 'RemoteDisconnected')
                else:
                    self.fail('The disconnected bootstrap must fail')
        self.assertEqual(server.requests, 2)


if __name__ == '__main__':
    unittest.main()
