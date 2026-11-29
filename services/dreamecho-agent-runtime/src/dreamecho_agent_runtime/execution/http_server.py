"""Bounded internal HTTP boundary. Runtime proposes; Core owns all durable business writes."""
from contextlib import contextmanager
from copy import deepcopy
from dataclasses import dataclass
from datetime import datetime, timezone
import hmac
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import math
import os
from pathlib import Path
import secrets
import socket
import ssl
from threading import BoundedSemaphore, Event, Lock, Thread
import time
from typing import Any, Callable, Mapping

from dreamecho_agent_runtime.context import BoundaryViolation, CanonicalValidator
from dreamecho_agent_runtime.model_adapters import DeterministicFixtureProvider, Provider, ProviderFailure
from dreamecho_agent_runtime.model_adapters.http_text import HttpTextProvider
from dreamecho_agent_runtime.model_adapters.deepseek_text import DeepSeekHttpTextProvider
from dreamecho_agent_runtime.model_adapters.media_speech import HttpSpeechProvider
from dreamecho_agent_runtime.model_adapters.image_video_execution import HttpImageVideoProvider
from dreamecho_agent_runtime.policy.authorization import HMACAuthorizationVerifier
from .serial import ActorStep, ExecutionResult, RuntimeExecutor
from .text_observation import TEXT_RESULT_HEADER, TEXT_RESULT_VERSION, TEXT_RESULT_MAX_BYTES, wire_text_result

EXECUTION_PATH = "/internal/dreamecho/v1/runtime-executions"
MAX_BODY_BYTES = 1024 * 1024
PERSONA_RESULT_VERSION = "persona-learning-v1"


@dataclass(frozen=True, repr=False)
class RuntimeHTTPConfig:
    host: str = "127.0.0.1"
    port: int = 9090
    mode: str = "production"
    service_bearer: str = ""
    authorization_hmac_key: bytes = b""
    tls_cert_file: str | None = None
    tls_key_file: str | None = None
    tls_client_ca_file: str | None = None
    max_body_bytes: int = MAX_BODY_BYTES
    request_timeout_seconds: float = 5
    provider_timeout_seconds: float = 30
    max_active_requests: int = 16
    max_cached_runs: int = 128
    cache_ttl_seconds: float = 900
    max_provider_calls_per_run: int = 256
    live_local_enabled: bool = False

    @classmethod
    def from_environment(cls, environment: Mapping[str, str] | None = None) -> "RuntimeHTTPConfig":
        env = os.environ if environment is None else environment
        try:
            return cls(host=env.get("DREAMECHO_RUNTIME_HOST", "127.0.0.1"),
                port=int(env.get("DREAMECHO_RUNTIME_PORT", "9090")),
                mode=env.get("DREAMECHO_RUNTIME_MODE", "production"),
                service_bearer=env.get("DREAMECHO_RUNTIME_SERVICE_BEARER", ""),
                authorization_hmac_key=env.get("DREAMECHO_RUNTIME_HMAC_SECRET", "").encode("utf-8"),
                tls_cert_file=env.get("DREAMECHO_RUNTIME_TLS_CERT"),
                tls_key_file=env.get("DREAMECHO_RUNTIME_TLS_KEY"),
                tls_client_ca_file=env.get("DREAMECHO_RUNTIME_CLIENT_CA"),
                request_timeout_seconds=float(env.get("DREAMECHO_RUNTIME_REQUEST_TIMEOUT_SECONDS", "5")),
                provider_timeout_seconds=float(env.get("DREAMECHO_RUNTIME_PROVIDER_TIMEOUT_SECONDS", "30")))
        except (ValueError, TypeError, UnicodeError):
            raise ValueError("runtime_environment_invalid") from None


def _validate_config(config: RuntimeHTTPConfig, provider: Provider) -> ssl.SSLContext | None:
    if config.mode not in {"production", "development-loopback", "development-live-loopback"}:
        raise ValueError("runtime_mode_invalid")
    if len(config.service_bearer.encode("utf-8")) < 32 or "\r" in config.service_bearer or "\n" in config.service_bearer:
        raise ValueError("service_bearer_must_be_at_least_32_bytes")
    HMACAuthorizationVerifier(config.authorization_hmac_key)
    if (isinstance(config.port, bool) or not isinstance(config.port, int) or not 0 <= config.port <= 65535 or
        not isinstance(config.max_body_bytes, int) or not 1 <= config.max_body_bytes <= MAX_BODY_BYTES or
        not isinstance(config.max_active_requests, int) or not 1 <= config.max_active_requests <= 64 or
        not isinstance(config.max_cached_runs, int) or not 1 <= config.max_cached_runs <= 1024 or
        not isinstance(config.max_provider_calls_per_run, int) or not 1 <= config.max_provider_calls_per_run <= 1024):
        raise ValueError("runtime_bound_invalid")
    for value, maximum in ((config.request_timeout_seconds, 30), (config.provider_timeout_seconds, 120),
                           (config.cache_ttl_seconds, 3600)):
        if isinstance(value, bool) or not isinstance(value, (int, float)) or not math.isfinite(value) or not 0 < value <= maximum:
            raise ValueError("runtime_timeout_invalid")
    if config.mode == "development-loopback":
        explicit_local_http = type(provider) in (HttpTextProvider, DeepSeekHttpTextProvider, HttpSpeechProvider, HttpImageVideoProvider) and provider.config.development_loopback
        if config.host not in {"127.0.0.1", "::1"} or not (isinstance(provider, DeterministicFixtureProvider) or explicit_local_http):
            raise ValueError("development_requires_loopback_fixture")
        return None
    if config.mode == "development-live-loopback":
        from .live_local_provider import validate_live_local_provider
        if (config.live_local_enabled is not True or config.host not in {"127.0.0.1", "::1"}
                or any((config.tls_cert_file, config.tls_key_file, config.tls_client_ca_file))
                or not validate_live_local_provider(provider)):
            raise ValueError("live_local_configuration_invalid")
        return None
    if provider.development_only:
        raise ValueError("fixture_provider_forbidden_in_production")
    if not all((config.tls_cert_file, config.tls_key_file, config.tls_client_ca_file)):
        raise ValueError("production_mtls_configuration_required")
    try:
        context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        context.minimum_version = ssl.TLSVersion.TLSv1_2
        context.verify_mode = ssl.CERT_REQUIRED
        context.load_cert_chain(config.tls_cert_file, config.tls_key_file)
        context.load_verify_locations(cafile=config.tls_client_ca_file)
        return context
    except (OSError, ssl.SSLError, ValueError):
        raise ValueError("production_mtls_configuration_invalid") from None


class _BoundedProvider:
    """A timed-out call is unknown. Its late result can never become a proposal."""

    def __init__(self, provider: Provider, timeout: float, slots: int, live_local_verified: bool = False):
        self._provider, self._timeout = provider, timeout
        self._slots = BoundedSemaphore(slots)
        self.identity, self.development_only = provider.identity, provider.development_only
        self.text_observation_supported = type(provider) in (HttpTextProvider, DeepSeekHttpTextProvider) or live_local_verified
        self._observation_lock = Lock()
        self._observation_overrides = {}

    def _observe(self, request, value):
        with self._observation_lock:
            key = request.provider_call_id, request.runtime_request_hash
            if key not in self._observation_overrides and len(self._observation_overrides) >= 256:
                del self._observation_overrides[next(iter(self._observation_overrides))]
            self._observation_overrides[key] = deepcopy(value)

    def transport_observation(self, call_id, request_hash):
        if not self.text_observation_supported:return None
        with self._observation_lock:
            value = self._observation_overrides.get((call_id, request_hash))
            if value is not None:return deepcopy(value)
        return self._provider.transport_observation(call_id, request_hash)

    @property
    def persona_result_supported(self):
        return getattr(self._provider, "persona_result_supported", False)

    def generate(self, request):
        if not self._slots.acquire(blocking=False):
            self._observe(request, {"state": "not_sent", "reason": "local_capacity_unavailable", "providerRequestHash": None})
            raise ProviderFailure("provider_capacity_unavailable")
        done, result = Event(), []

        def invoke():
            try:
                generated = self._provider.generate(request)
                result.append((True, generated if hasattr(generated, "private_persona_result") else list(generated)))
            except BaseException as error:
                result.append((False, error))
            finally:
                self._slots.release()
                done.set()

        try:
            Thread(target=invoke, name="dreamecho-provider", daemon=True).start()
        except Exception:
            self._slots.release()
            self._observe(request, {"state": "not_sent", "reason": "local_capacity_unavailable", "providerRequestHash": None})
            raise ProviderFailure("provider_not_started") from None
        if not done.wait(self._timeout):
            if self.text_observation_supported:
                value = self._provider.transport_observation(request.provider_call_id, request.runtime_request_hash)
                if value is None:
                    value = {"state": "unknown", "outputState": "unknown", "providerRequestHash": None,
                        "observedResponseBytesHash": None, "observedResponseBytes": 0, "reason": "deadline_elapsed"}
                elif value["state"] == "unknown":value["reason"] = "deadline_elapsed"
                self._observe(request, value)
            raise TimeoutError("provider_outcome_unknown")
        success, value = result[0]
        if not success:
            if isinstance(value, ProviderFailure):
                raise ProviderFailure("provider_failed") from None
            raise RuntimeError("provider_outcome_unknown") from None
        return value


@dataclass
class _RunEntry:
    executor: RuntimeExecutor
    expires_at: float
    leases: int = 0


class HTTPExecutorCache:
    """Bounded process-local guards, never durable admission evidence.

    Full caches fail closed. Inactive entries expire; Core must prevent all replay
    across expiration, process restart, replicas, or uncertain HTTP outcomes.
    """

    def __init__(self, *, factory: Callable[[], RuntimeExecutor], max_runs: int, ttl_seconds: float):
        self._factory, self._max_runs, self._ttl = factory, max_runs, ttl_seconds
        self._lock = Lock()
        self._entries: dict[str, _RunEntry] = {}

    @contextmanager
    def lease(self, run_id: str):
        with self._lock:
            tick = time.monotonic()
            for key, entry in list(self._entries.items()):
                if entry.expires_at <= tick and not entry.leases:
                    del self._entries[key]
            if run_id not in self._entries:
                if len(self._entries) >= self._max_runs:
                    raise BoundaryViolation("runtime_run_capacity_unavailable")
                self._entries[run_id] = _RunEntry(self._factory(), tick + self._ttl)
            entry = self._entries[run_id]
            if entry.leases:
                raise BoundaryViolation("runtime_run_in_progress")
            entry.leases += 1
        try:
            yield entry.executor
        finally:
            with self._lock:
                entry.leases -= 1


def _wire_result(result: ExecutionResult) -> dict[str, Any]:
    body = {"status": result.status, "proposals": [value.to_wire() for value in result.proposals],
            "attemptedProviderCallIds": list(result.attempted_provider_call_ids), "fixtureOnly": result.fixture_only}
    if result.failed_step_id is not None:
        body["failedStepId"] = result.failed_step_id
    if result.error_code is not None:
        body["errorCode"] = result.error_code
    return body


def _request_id() -> str:
    alphabet, value, encoded = "0123456789abcdefghjkmnpqrstvwxyz", secrets.randbits(128), ""
    for _ in range(26):
        encoded, value = alphabet[value & 31] + encoded, value >> 5
    return "de_request_" + encoded


def _object_pairs(pairs):
    result = {}
    for key, value in pairs:
        if key in result:
            raise BoundaryViolation("duplicate_json_key")
        result[key] = value
    return result


def _invalid_constant(_value):
    raise BoundaryViolation("invalid_json")


class _DeadlineReader:
    """Use one deadline for request line, headers and body, including slow-drip senders."""

    def __init__(self, stream, connection, timeout):
        self._stream, self._connection = stream, connection
        self._deadline, self._buffer = time.monotonic() + timeout, bytearray()

    def _receive(self, maximum):
        remaining = self._deadline - time.monotonic()
        if remaining <= 0:
            raise TimeoutError("request_deadline_exceeded")
        self._connection.settimeout(remaining)
        return self._stream.read1(maximum)

    def readline(self, size=-1):
        while True:
            boundary = len(self._buffer) if size < 0 else min(size, len(self._buffer))
            newline = self._buffer.find(b"\n", 0, boundary)
            if newline >= 0:
                boundary = newline + 1
            if newline >= 0 or (size >= 0 and len(self._buffer) >= size):
                result = bytes(self._buffer[:boundary])
                del self._buffer[:boundary]
                return result
            chunk = self._receive(65536)
            if not chunk:
                result, self._buffer = bytes(self._buffer), bytearray()
                return result
            self._buffer.extend(chunk)

    def read(self, size):
        result = bytearray(self._buffer[:size])
        del self._buffer[:size]
        while len(result) < size:
            chunk = self._receive(min(65536, size - len(result)))
            if not chunk:
                break
            result.extend(chunk)
        return bytes(result)

    def close(self):
        self._stream.close()

    def discard(self, count, seconds):
        previous = self._deadline
        self._deadline = min(previous, time.monotonic() + seconds)
        try:
            self.read(count)
        finally:
            self._deadline = previous


class _RuntimeHandler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"
    server_version = "DreamEchoRuntime"
    sys_version = ""

    def setup(self):
        super().setup()
        self.rfile = _DeadlineReader(self.rfile, self.connection, self.server.config.request_timeout_seconds)
        self._response_request_id, self._response_traceparent = _request_id(), None
        self._response_runtime_version = None
        self._body_consumed = False

    def _read_correlation(self):
        for header, definition in (("X-DreamEcho-Request-Id", "RequestId"), ("traceparent", "TraceParent")):
            values = self.headers.get_all(header, [])
            if len(values) > 1:
                raise BoundaryViolation("duplicate_correlation_header")
            if values:
                self.server.validator.validate(definition, values[0])
                if definition == "RequestId":
                    self._response_request_id = values[0]
                else:
                    self._response_traceparent = values[0]

    def log_message(self, *_args):
        pass

    def log_error(self, *_args):
        pass

    def _send(self, status: int, body: dict[str, Any], content_type: str):
        encoded = json.dumps(body, ensure_ascii=False, allow_nan=False, separators=(",", ":")).encode("utf-8")
        if self._response_runtime_version is not None and len(encoded) > TEXT_RESULT_MAX_BYTES:
            self._response_runtime_version = None
            raise BoundaryViolation("runtime_text_result_budget")
        self.send_response(status)
        self.send_header("Content-Type", content_type)
        self.send_header("Content-Length", str(len(encoded)))
        self.send_header("Cache-Control", "no-store")
        self.send_header("X-DreamEcho-Request-Id", self._response_request_id)
        if self._response_runtime_version is not None:
            self.send_header(TEXT_RESULT_HEADER, self._response_runtime_version)
        if self._response_traceparent is not None:
            self.send_header("traceparent", self._response_traceparent)
        self.send_header("Connection", "close")
        self.end_headers()
        self.wfile.write(encoded)
        self.wfile.flush()
        # An unread POST body can turn a sent 401 into a TCP reset on Windows.
        # Discard only a bounded, well-framed body after sending the response;
        # never parse it or resolve credentials, and never prolong admission.
        if not self._body_consumed and hasattr(self, "headers"):
            self._body_consumed = True
            lengths = self.headers.get_all("Content-Length", [])
            if (not self.headers.get_all("Transfer-Encoding", []) and len(lengths) == 1
                    and lengths[0].isascii() and lengths[0].isdigit() and len(lengths[0]) <= 10
                    and 0 < int(lengths[0]) <= self.server.config.max_body_bytes):
                try:
                    self.rfile.discard(int(lengths[0]), .1)
                except OSError:
                    pass
        self.close_connection = True

    def _problem(self, status: int, code: str):
        self._response_runtime_version = None
        body = {"type": "urn:dreamecho:problem:runtime-admission", "title": "Runtime request could not be admitted",
                "status": status, "errorCode": code, "requestId": self._response_request_id,
                "retryable": False, "details": {}}
        self.server.validator.validate("ProblemDetails", body)
        self._send(status, body, "application/problem+json")

    def send_error(self, code, message=None, explain=None):
        self._problem(400 if code != 404 else 404, "DREAMECHO_REQUEST_INVALID")

    def do_GET(self):
        self._problem(404, "DREAMECHO_RESOURCE_NOT_FOUND")

    def do_POST(self):
        try:
            self._read_correlation()
            if self.path != EXECUTION_PATH:
                self._problem(404, "DREAMECHO_RESOURCE_NOT_FOUND")
                return
            if self.server.config.mode == "production":
                if (not isinstance(self.connection, ssl.SSLSocket) or
                    self.connection.context.verify_mode != ssl.CERT_REQUIRED or
                    not self.connection.getpeercert(binary_form=True)):
                    self._problem(401, "DREAMECHO_IDENTITY_UNAUTHENTICATED")
                    return
            authorization = self.headers.get_all("Authorization", [])
            expected = ("Bearer " + self.server.config.service_bearer).encode("utf-8")
            if len(authorization) != 1 or not hmac.compare_digest(authorization[0].encode("utf-8"), expected):
                self._problem(401, "DREAMECHO_IDENTITY_UNAUTHENTICATED")
                return
            lengths = self.headers.get_all("Content-Length", [])
            if (self.headers.get_all("Transfer-Encoding", []) or len(lengths) != 1 or
                not lengths[0].isascii() or not lengths[0].isdigit() or
                len(lengths[0]) > 10 or not 0 < int(lengths[0]) <= self.server.config.max_body_bytes or
                self.headers.get_content_type() != "application/json"):
                self._problem(400, "DREAMECHO_REQUEST_INVALID")
                return
            expected_length = int(lengths[0])
            raw = self.rfile.read(expected_length)
            self._body_consumed = len(raw) == expected_length
            if len(raw) != expected_length:
                raise BoundaryViolation("incomplete_body")
            versions = self.headers.get_all(TEXT_RESULT_HEADER, [])
            if versions and (len(versions) != 1 or versions[0] not in (TEXT_RESULT_VERSION, PERSONA_RESULT_VERSION) or self.server.text_observer is None):
                raise BoundaryViolation("runtime_result_version_invalid")
            if versions:
                # Required before any provider boundary; old schema installations fail closed.
                self.server.validator.validate("RuntimeTextUsageAbsentV1", {"kind": "absent"})
            self.connection.settimeout(self.server.config.request_timeout_seconds)
            body = json.loads(raw.decode("utf-8"), object_pairs_hook=_object_pairs, parse_constant=_invalid_constant)
            self.server.validator.validate("RuntimeExecutionRequest", body)
            persona = any("personaLearning" in step["contextPack"] for step in body["steps"])
            if persona and versions != [PERSONA_RESULT_VERSION]:
                raise BoundaryViolation("persona_transport_required")
            if versions == [PERSONA_RESULT_VERSION]:
                if not persona:
                    raise BoundaryViolation("persona_context_required")
                # Reject an old schema installation before crossing the provider boundary.
                try:
                    self.server.validator.validate("RuntimePersonaTextExecutionResultV1", {})
                except BoundaryViolation as error:
                    if str(error) != "schema_invalid":
                        raise
            if versions and any("maxOutputTokens" not in step["sentDispatch"]["budget"] for step in body["steps"]):
                raise BoundaryViolation("text_signed_output_budget_required")
            capabilities = self.headers.get_all("X-DreamEcho-Capability", [])
            first_proof = body["steps"][0]["capabilityGrants"][0]["proof"]
            if len(capabilities) != 1 or not hmac.compare_digest(capabilities[0].encode("utf-8"), first_proof.encode("utf-8")):
                self._problem(403, "DREAMECHO_IDENTITY_FORBIDDEN")
                return
            steps = [ActorStep(context_pack=step["contextPack"], current_working_intent=step["currentWorkingIntent"],
                       execution_source_manifest=step["executionSourceManifest"], capability_grants=step["capabilityGrants"],
                       sent_dispatch=step["sentDispatch"], expected_world_revision=step["expectedWorldRevision"])
                     for step in body["steps"]]
            with self.server.executors.lease(steps[0].context_pack["runId"]) as executor:
                # Preserve the legacy executor/decorator call signature. Only
                # explicitly negotiated private execution receives the new flag.
                execution = (executor.execute(steps, persona_transport=True)
                             if versions == [PERSONA_RESULT_VERSION] else executor.execute(steps))
                result = _wire_result(execution)
            self.server.validator.validate("RuntimeExecutionResult", result)
            if versions:
                result = wire_text_result(result, steps, self.server.text_observer, self.server.validator, execution.text_observations)
                if versions == [PERSONA_RESULT_VERSION]:
                    result = {"schemaVersion": "1", "textResult": result, "privatePersonaResults": list(execution.private_persona_results)}
                    self.server.validator.validate("RuntimePersonaTextExecutionResultV1", result)
                self._response_runtime_version = versions[0]
            self._send(200, result, "application/json")
        except BoundaryViolation as error:
            if str(error) == "runtime_run_capacity_unavailable":
                self._problem(503, "DREAMECHO_SERVICE_UNAVAILABLE")
            elif str(error) == "runtime_text_result_budget":
                self._problem(503, "DREAMECHO_SERVICE_UNAVAILABLE")
            elif str(error) == "runtime_run_in_progress":
                self._problem(409, "DREAMECHO_WORLD_BRANCH_BUSY")
            else:
                self._problem(400, "DREAMECHO_REQUEST_INVALID")
        except (ValueError, TypeError, UnicodeError, RecursionError, TimeoutError):
            self._problem(400, "DREAMECHO_REQUEST_INVALID")
        except (BrokenPipeError, ConnectionError):
            self.close_connection = True
        except Exception:
            self._problem(500, "DREAMECHO_SERVICE_UNAVAILABLE")


class RuntimeHTTPServer(ThreadingHTTPServer):
    daemon_threads = True
    block_on_close = False

    def shutdown(self):
        gate = getattr(self, 'live_local_send_gate', None)
        if gate is not None:
            gate.close()
        return super().shutdown()

    def server_close(self):
        gate = getattr(self, 'live_local_send_gate', None)
        if gate is not None:
            gate.close()
        return super().server_close()

    def __init__(self, config: RuntimeHTTPConfig, tls_context: ssl.SSLContext | None,
                 validator: CanonicalValidator, executors: HTTPExecutorCache):
        self.config, self._tls_context, self.validator, self.executors = config, tls_context, validator, executors
        self.text_observer = None
        self._request_slots = BoundedSemaphore(config.max_active_requests)
        if config.host == "::1":
            self.address_family = socket.AF_INET6
        super().__init__((config.host, config.port), _RuntimeHandler)

    def process_request(self, request, client_address):
        if not self._request_slots.acquire(blocking=False):
            self.shutdown_request(request)
            return
        try:
            super().process_request(request, client_address)
        except Exception:
            self._request_slots.release()
            raise

    def process_request_thread(self, request, client_address):
        try:
            request.settimeout(self.config.request_timeout_seconds)
            if self._tls_context is not None:
                request = self._tls_context.wrap_socket(request, server_side=True)
            super().process_request_thread(request, client_address)
        except (OSError, ssl.SSLError):
            request.close()
        finally:
            self._request_slots.release()

    def handle_error(self, request, client_address):
        # Default socketserver logging includes exception text; private bodies must never reach logs.
        pass


def create_server(*, config: RuntimeHTTPConfig, provider: Provider, validator: CanonicalValidator,
                  now: Callable[[], datetime] | None = None) -> RuntimeHTTPServer:
    tls_context = _validate_config(config, provider)
    verifier = HMACAuthorizationVerifier(config.authorization_hmac_key)
    bounded_provider = _BoundedProvider(provider, config.provider_timeout_seconds, config.max_active_requests, config.mode == "development-live-loopback")
    executors = HTTPExecutorCache(factory=lambda: RuntimeExecutor(provider=bounded_provider, validator=validator,
        now=now or (lambda: datetime.now(timezone.utc)), verifier=verifier,
        development_mode=config.mode == "development-loopback", max_attempted_calls=config.max_provider_calls_per_run),
        max_runs=config.max_cached_runs, ttl_seconds=config.cache_ttl_seconds)
    server = RuntimeHTTPServer(config, tls_context, validator, executors)
    server.text_observer = bounded_provider if bounded_provider.text_observation_supported else None
    return server


def main() -> int:
    """CLI deliberately enables only the named fixture; real providers require explicit application wiring."""
    try:
        config = RuntimeHTTPConfig.from_environment()
        if config.mode != "development-loopback":
            raise ValueError("production_provider_not_configured")
        schema = Path(__file__).resolve().parents[5] / "contracts/json-schema/dreamecho.schema.json"
        server = create_server(config=config, provider=DeterministicFixtureProvider(), validator=CanonicalValidator(schema))
    except (ValueError, OSError, BoundaryViolation):
        print("DreamEcho Runtime refused startup: explicit valid service configuration required.", flush=True)
        return 2
    print("DreamEcho Runtime listening in development-loopback mode; fixtureOnly=true.", flush=True)
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        server.server_close()
    return 0

