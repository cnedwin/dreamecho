"""Real loopback HTTP exercises synthetic HMAC admission without purchased inference."""
from contextlib import contextmanager, redirect_stderr, redirect_stdout
from copy import deepcopy
import base64
import hashlib
import hmac
import http.client
import importlib
import io
import json
import socket
import ssl
from pathlib import Path
import threading
import time
import unittest

import rfc8785

from dreamecho_agent_runtime.context import CanonicalValidator
from dreamecho_agent_runtime.model_adapters import DeterministicFixtureProvider, ProviderFailure
from dreamecho_agent_runtime.policy import authorization
from runtime_fixtures import ROOT, NOW
from test_working_input import working_step

KEY = b"synthetic-runtime-hmac-key-32-bytes-minimum"
BEARER = "synthetic-service-bearer-token-32-bytes-minimum"
PATH = "/internal/dreamecho/v1/runtime-executions"


def sign_grant(grant):
    body = {k: v for k, v in grant.items() if k != "proof"}
    grant["proof"] = base64.urlsafe_b64encode(hmac.digest(KEY, rfc8785.dumps(body), "sha256")).rstrip(b"=").decode()


def sign_dispatch(dispatch):
    body = deepcopy(dispatch)
    body["sendBoundary"].pop("consumptionProofHash", None)
    dispatch["sendBoundary"]["consumptionProofHash"] = "sha256:" + hmac.new(KEY, rfc8785.dumps(body), hashlib.sha256).hexdigest()


def request_body(steps=None):
    values = []
    for step in steps if steps is not None else [working_step()]:
        grants, dispatch = deepcopy(step.capability_grants), deepcopy(step.sent_dispatch)
        for grant in grants:
            sign_grant(grant)
        sign_dispatch(dispatch)
        values.append({"contextPack": step.context_pack, "currentWorkingIntent": step.current_working_intent,
            "executionSourceManifest": step.execution_source_manifest, "capabilityGrants": grants,
            "sentDispatch": dispatch, "expectedWorldRevision": step.expected_world_revision})
    return {"schemaVersion": "1", "steps": values}


class HMACVerifierTests(unittest.TestCase):
    def verifier(self):
        self.assertTrue(hasattr(authorization, "HMACAuthorizationVerifier"),
                        "Runtime needs authentic HMAC verification, not signature presence")
        return authorization.HMACAuthorizationVerifier(KEY)

    def test_hmac_checks_every_grant_field_and_every_dispatch_field(self):
        verifier = self.verifier()
        body = request_body()
        grant = body["steps"][0]["capabilityGrants"][0]
        dispatch = body["steps"][0]["sentDispatch"]
        self.assertTrue(verifier.verify_grant(grant))
        self.assertTrue(verifier.verify_dispatch(dispatch))
        for name, value in (("sourceVersion", "sha256:" + "b" * 64), ("action", "proposal.submit"),
                            ("proof", "A" * 43)):
            changed = deepcopy(grant)
            changed[name] = value
            self.assertFalse(verifier.verify_grant(changed))
        for mutate in (lambda d: d.update(providerIdempotencyKey="tampered-" + "a" * 32),
                       lambda d: d.update(requestHash="sha256:" + "b" * 64),
                       lambda d: d["sendBoundary"].update(consumedAt="2026-10-31T00:00:01Z"),
                       lambda d: d["sendBoundary"].update(consumptionProofHash="sha256:" + "0" * 64)):
            changed = deepcopy(dispatch)
            mutate(changed)
            self.assertFalse(verifier.verify_dispatch(changed))

    def test_short_hmac_secret_is_refused_and_secret_is_not_in_representation(self):
        verifier = self.verifier()
        with self.assertRaises(ValueError):
            authorization.HMACAuthorizationVerifier(b"short")
        self.assertNotIn(KEY.decode(), repr(verifier))

    def test_environment_hmac_secret_is_explicit_and_missing_configuration_refuses(self):
        verifier = self.verifier()
        loaded = authorization.HMACAuthorizationVerifier.from_environment({"DREAMECHO_RUNTIME_HMAC_SECRET": KEY.decode()})
        body = request_body()["steps"][0]
        self.assertTrue(loaded.verify_grant(body["capabilityGrants"][0]))
        with self.assertRaises(ValueError):
            authorization.HMACAuthorizationVerifier.from_environment({})


class HTTPTransportTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.validator = CanonicalValidator(ROOT / "contracts/json-schema/dreamecho.schema.json")

    def module(self):
        name = "dreamecho_agent_runtime.execution.http_server"
        self.assertIsNotNone(importlib.util.find_spec(name), "Runtime needs a bounded actual HTTP transport")
        return importlib.import_module(name)

    @contextmanager
    def server(self, provider=None, **options):
        module = self.module()
        config = module.RuntimeHTTPConfig(host="127.0.0.1", port=0, mode="development-loopback",
            service_bearer=BEARER, authorization_hmac_key=KEY, **options)
        server = module.create_server(config=config, provider=provider or DeterministicFixtureProvider(),
                                      validator=self.validator, now=lambda: NOW)
        thread = threading.Thread(target=server.serve_forever, kwargs={"poll_interval": .02}, daemon=True)
        thread.start()
        try:
            yield server
        finally:
            server.shutdown()
            server.server_close()
            thread.join(2)

    def post(self, server, body, **header_changes):
        headers = {"Content-Type": "application/json", "Authorization": "Bearer " + BEARER,
                   "X-DreamEcho-Capability": body["steps"][0]["capabilityGrants"][0]["proof"]}
        headers.update(header_changes)
        connection = http.client.HTTPConnection("127.0.0.1", server.server_port, timeout=3)
        try:
            connection.request("POST", PATH, json.dumps(body).encode(), headers)
            response = connection.getresponse()
            data = json.loads(response.read())
            self.assertIsNotNone(response.getheader("X-DreamEcho-Request-Id"), "Runtime must emit canonical request-id headers")
            self.validator.validate("RequestId", response.getheader("X-DreamEcho-Request-Id"))
            if "X-DreamEcho-Request-Id" in headers:
                self.assertEqual(response.getheader("X-DreamEcho-Request-Id"), headers["X-DreamEcho-Request-Id"])
            if "traceparent" in headers:
                self.assertEqual(response.getheader("traceparent"), headers["traceparent"])
            return response.status, data
        finally:
            connection.close()

    def test_actual_http_requires_working_input_and_returns_canonical_proposals(self):
        with self.server() as server:
            body = request_body()
            status, result = self.post(server, body)
            self.assertEqual(status, 200)
            self.validator.validate("RuntimeExecutionResult", result)
            self.assertEqual(result["status"], "proposed")
            self.assertTrue(result["fixtureOnly"])
            self.assertEqual(result["proposals"][0]["sourceManifest"], body["steps"][0]["executionSourceManifest"])
            missing = request_body()
            del missing["steps"][0]["currentWorkingIntent"]
            status, problem = self.post(server, missing)
            self.assertEqual(status, 400)
            self.validator.validate("ProblemDetails", problem)

    def test_safe_request_identity_and_trace_are_returned_in_contract_headers(self):
        with self.server() as server:
            status, result = self.post(server, request_body(), **{
                "X-DreamEcho-Request-Id": "de_request_" + "1" * 26,
                "traceparent": "00-" + "1" * 32 + "-" + "2" * 16 + "-01"})
            self.assertEqual(status, 200)
            self.assertEqual(result["status"], "proposed")

    def test_same_run_in_progress_returns_bounded_conflict(self):
        entered, release = threading.Event(), threading.Event()
        class SlowProvider(DeterministicFixtureProvider):
            def generate(self, request):
                entered.set()
                release.wait(2)
                return super().generate(request)
        with self.server(provider=SlowProvider(), provider_timeout_seconds=1) as server:
            first = threading.Thread(target=lambda: self.post(server, request_body()), daemon=True)
            first.start()
            self.assertTrue(entered.wait(1))
            try:
                started = time.monotonic()
                status, problem = self.post(server, request_body())
                self.assertEqual(status, 409)
                self.assertLess(time.monotonic() - started, .5)
                self.validator.validate("ProblemDetails", problem)
            finally:
                release.set()
                first.join(2)

    def test_run_attempt_limit_prevents_more_calls_and_expired_inactive_cache_entry_frees_capacity(self):
        with self.server(max_provider_calls_per_run=1) as server:
            self.assertEqual(self.post(server, request_body())[1]["status"], "proposed")
            status, result = self.post(server, request_body([working_step(suffix="1")]))
            self.assertEqual(status, 200)
            self.assertEqual(result["errorCode"], "runtime_run_call_limit")
            self.assertEqual(result["attemptedProviderCallIds"], [])
        with self.server(max_cached_runs=1, cache_ttl_seconds=.01) as server:
            self.assertEqual(self.post(server, request_body())[1]["status"], "proposed")
            time.sleep(.02)
            # Guard expiration is deliberately process-local; Core still owns durable admission.
            self.assertEqual(self.post(server, request_body())[1]["status"], "proposed")

    def test_actual_tls_requires_client_certificate_then_checks_service_identity(self):
        module = self.module()
        directory = Path(__file__).parent / "fixtures/tls"
        cert, key = directory / "synthetic-test-cert.pem", directory / "synthetic-test-key.pem"
        class NeverCalledSyntheticProvider:
            identity = "deterministic-fixture:test-only"
            development_only = False
            def generate(self, request):
                raise AssertionError("TLS authentication tests never invoke inference")
        config = module.RuntimeHTTPConfig(host="127.0.0.1", port=0, mode="production",
            service_bearer=BEARER, authorization_hmac_key=KEY,
            tls_cert_file=str(cert), tls_key_file=str(key), tls_client_ca_file=str(cert))
        server = module.create_server(config=config, provider=NeverCalledSyntheticProvider(), validator=self.validator,
                                      now=lambda: NOW)
        thread = threading.Thread(target=server.serve_forever, kwargs={"poll_interval": .02}, daemon=True)
        thread.start()
        try:
            anonymous_context = ssl.create_default_context(cafile=str(cert))
            anonymous = http.client.HTTPSConnection("127.0.0.1", server.server_port, context=anonymous_context, timeout=2)
            with self.assertRaises((ssl.SSLError, OSError, http.client.HTTPException)):
                anonymous.request("POST", PATH, b"{}", {"Authorization": "Bearer " + BEARER})
                anonymous.getresponse()
            anonymous.close()
            client_context = ssl.create_default_context(cafile=str(cert))
            client_context.load_cert_chain(str(cert), str(key))
            client = http.client.HTTPSConnection("127.0.0.1", server.server_port, context=client_context, timeout=2)
            client.request("POST", PATH, b"{}", {"Authorization": "Bearer wrong"})
            response = client.getresponse()
            self.assertEqual(response.status, 401)
            self.validator.validate("ProblemDetails", json.loads(response.read()))
            client.close()
            # A real verified TLS peer and a bearer still do not authorize a forged body grant.
            client = http.client.HTTPSConnection("127.0.0.1", server.server_port, context=client_context, timeout=2)
            body = request_body()
            body["steps"][0]["capabilityGrants"][1]["proof"] = "A" * 43
            client.request("POST", PATH, json.dumps(body).encode(), {"Authorization": "Bearer " + BEARER,
                "Content-Type": "application/json", "X-DreamEcho-Capability": body["steps"][0]["capabilityGrants"][0]["proof"]})
            response = client.getresponse()
            self.assertEqual(response.status, 200)
            result = json.loads(response.read())
            self.assertEqual(result["status"], "rejected")
            self.assertEqual(result["attemptedProviderCallIds"], [])
            client.close()
        finally:
            server.shutdown()
            server.server_close()
            thread.join(2)

    def test_same_run_reuses_replay_guard_across_http_requests(self):
        with self.server() as server:
            body = request_body()
            self.assertEqual(self.post(server, body)[1]["status"], "proposed")
            status, repeated = self.post(server, body)
            self.assertEqual(status, 200)
            self.assertEqual(repeated["status"], "rejected")
            self.assertEqual(repeated["attemptedProviderCallIds"], [])

    def test_header_presence_does_not_authorize_unverified_body_grants(self):
        with self.server() as server:
            body = request_body()
            body["steps"][0]["capabilityGrants"][1]["proof"] = "A" * 43
            status, result = self.post(server, body)
            self.assertEqual(status, 200)
            self.assertEqual(result["status"], "rejected")
            self.assertEqual(result["attemptedProviderCallIds"], [])
            self.assertEqual(result["errorCode"], "capability_proof_invalid")

    def test_forged_dispatch_and_tampered_body_never_cross_provider_boundary(self):
        with self.server() as server:
            for mode in ("dispatch", "working"):
                body = request_body()
                if mode == "dispatch":
                    body["steps"][0]["sentDispatch"]["budget"]["normalLimit"] += 1
                else:
                    body["steps"][0]["currentWorkingIntent"]["intent"]["text"] = "secret tamper"
                status, result = self.post(server, body)
                self.assertEqual(status, 200)
                self.assertEqual(result["status"], "rejected")
                self.assertEqual(result["attemptedProviderCallIds"], [])

    def test_missing_or_wrong_service_identity_and_capability_header_are_denied(self):
        with self.server() as server:
            for headers in ({"Authorization": "Bearer wrong"}, {"X-DreamEcho-Capability": "unverified"}):
                status, problem = self.post(server, request_body(), **headers)
                self.assertIn(status, (401, 403))
                self.validator.validate("ProblemDetails", problem)

    def test_body_limit_duplicate_keys_and_chunked_body_are_rejected(self):
        with self.server(max_body_bytes=1024) as server:
            status, problem = self.post(server, request_body())
            self.assertEqual(status, 400)
            self.validator.validate("ProblemDetails", problem)
        with self.server() as server:
            for payload, extra in ((b'{"schemaVersion":"1","schemaVersion":"1","steps":[]}', {}),
                                   (b"0\r\n\r\n", {"Transfer-Encoding": "chunked"})):
                connection = http.client.HTTPConnection("127.0.0.1", server.server_port, timeout=3)
                headers = {"Content-Type": "application/json", "Authorization": "Bearer " + BEARER,
                           "X-DreamEcho-Capability": "A" * 43, **extra}
                connection.request("POST", PATH, payload, headers)
                response = connection.getresponse()
                self.assertEqual(response.status, 400)
                self.validator.validate("ProblemDetails", json.loads(response.read()))
                connection.close()

    def test_incomplete_body_has_bounded_wait_and_redacted_response(self):
        with self.server(request_timeout_seconds=.1) as server:
            with socket.create_connection(("127.0.0.1", server.server_port), timeout=2) as connection:
                connection.sendall(("POST " + PATH + " HTTP/1.1\r\nHost: localhost\r\nContent-Length: 999\r\n"
                    "Content-Type: application/json\r\nAuthorization: Bearer " + BEARER + "\r\n\r\nsecret").encode())
                started = time.monotonic()
                data = connection.recv(4096)
                self.assertLess(time.monotonic() - started, 1)
                self.assertIn(b"400", data)
                self.assertNotIn(b"secret", data)

    def test_body_deadline_cannot_be_extended_by_slow_drip(self):
        with self.server(request_timeout_seconds=.12) as server:
            with socket.create_connection(("127.0.0.1", server.server_port), timeout=2) as connection:
                connection.sendall(("POST " + PATH + " HTTP/1.1\r\nHost: localhost\r\nContent-Length: 20\r\n"
                    "Content-Type: application/json\r\nAuthorization: Bearer " + BEARER + "\r\n\r\n").encode())
                def drip():
                    try:
                        for _ in range(20):
                            connection.sendall(b"s")
                            time.sleep(.03)
                    except OSError:
                        pass
                sender = threading.Thread(target=drip, daemon=True)
                sender.start()
                started = time.monotonic()
                data = connection.recv(4096)
                elapsed = time.monotonic() - started
                self.assertIn(b"400", data)
                self.assertLess(elapsed, .35)
            sender.join(1)

    def test_provider_errors_and_body_data_are_absent_from_logs_and_http_errors(self):
        class BrokenProvider(DeterministicFixtureProvider):
            def generate(self, request):
                raise RuntimeError("sensitive-provider-body-never-log")
        captured = io.StringIO()
        with redirect_stderr(captured), redirect_stdout(captured), self.server(provider=BrokenProvider()) as server:
            status, result = self.post(server, request_body())
            self.assertEqual(status, 200)
            self.assertEqual(result["status"], "provider_unknown")
            self.assertNotIn("sensitive-provider-body-never-log", json.dumps(result))
        self.assertEqual(captured.getvalue(), "")

    def test_provider_timeout_returns_no_candidate_and_blocks_replanning_run(self):
        release = threading.Event()
        class SlowProvider(DeterministicFixtureProvider):
            def generate(self, request):
                release.wait(2)
                return super().generate(request)
        try:
            with self.server(provider=SlowProvider(), provider_timeout_seconds=.05) as server:
                status, result = self.post(server, request_body())
                self.assertEqual(status, 200)
                self.assertEqual(result["status"], "provider_unknown")
                self.assertEqual(result["proposals"], [])
                self.assertEqual(len(result["attemptedProviderCallIds"]), 1)
                next_step = working_step(suffix="1")
                status, replay = self.post(server, request_body([next_step]))
                self.assertEqual(replay["status"], "rejected")
                self.assertEqual(replay["attemptedProviderCallIds"], [])
        finally:
            release.set()

    def test_different_runs_are_not_serialized_behind_a_slow_run(self):
        entered, release = threading.Event(), threading.Event()
        class BlockOneRun(DeterministicFixtureProvider):
            def generate(self, request):
                if request.step_id == "actor-0":
                    entered.set()
                    release.wait(2)
                return super().generate(request)
        with self.server(provider=BlockOneRun(), provider_timeout_seconds=1) as server:
            results = []
            thread = threading.Thread(target=lambda: results.append(self.post(server, request_body())), daemon=True)
            thread.start()
            self.assertTrue(entered.wait(1))
            second = request_body([working_step(suffix="1")])
            step = second["steps"][0]
            new_run = "de_run_" + "1" * 26
            step["contextPack"]["runId"] = step["sentDispatch"]["runId"] = new_run
            for grant in step["capabilityGrants"]:
                grant["runId"] = new_run
                sign_grant(grant)
            from runtime_fixtures import seal
            from test_working_input import reseal
            seal(step["contextPack"])
            reseal(step["contextPack"], step["currentWorkingIntent"], step["executionSourceManifest"], step["sentDispatch"])
            sign_dispatch(step["sentDispatch"])
            started = time.monotonic()
            self.assertEqual(self.post(server, second)[1]["status"], "proposed")
            self.assertLess(time.monotonic() - started, .8)
            release.set()
            thread.join(2)
            self.assertEqual(results[0][1]["status"], "proposed")

    def test_full_run_cache_refuses_new_run_without_forgetting_existing_replay_guard(self):
        with self.server(max_cached_runs=1) as server:
            self.assertEqual(self.post(server, request_body())[1]["status"], "proposed")
            second = request_body([working_step(suffix="1")])
            second["steps"][0]["contextPack"]["runId"] = "de_run_" + "1" * 26
            status, problem = self.post(server, second)
            self.assertEqual(status, 503)
            self.validator.validate("ProblemDetails", problem)
            self.assertEqual(self.post(server, request_body())[1]["status"], "rejected")

    def test_production_is_closed_without_mtls_and_development_only_binds_literal_loopback(self):
        module = self.module()
        for options in ({}, {"mode": "production", "service_bearer": BEARER, "authorization_hmac_key": KEY},
                        {"mode": "development-loopback", "host": "0.0.0.0", "service_bearer": BEARER,
                         "authorization_hmac_key": KEY}):
            with self.subTest(options=tuple(options)), self.assertRaises(ValueError):
                module.create_server(config=module.RuntimeHTTPConfig(port=0, **options),
                    provider=DeterministicFixtureProvider(), validator=self.validator, now=lambda: NOW)


if __name__ == "__main__":
    unittest.main()
