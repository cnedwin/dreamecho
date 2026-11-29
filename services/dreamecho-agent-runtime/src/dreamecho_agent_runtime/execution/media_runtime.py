"""TTS candidate producer for one already-consumed independent media task.

No database access, wallet, fallback, new turn, user credentials or URL follows.
The bounded local replay guard is subordinate to Core's durable consumption.
"""
from copy import deepcopy
from dataclasses import dataclass
from datetime import datetime, timezone
import base64
import hashlib
import hmac
from threading import Lock
from typing import Callable

import rfc8785

from dreamecho_agent_runtime.context import BoundaryViolation, CanonicalValidator
from dreamecho_agent_runtime.model_adapters.http_text import _json
from dreamecho_agent_runtime.model_adapters.media_speech import HttpSpeechProvider, SpeechObservation, MAX_MEDIA_BYTES
from .http_server import RuntimeHTTPConfig, RuntimeHTTPServer, _RuntimeHandler, _validate_config

MEDIA_PATH = "/internal/dreamecho/v1/player-tts-executions"
MEDIA_VERSION = "player-tts-v1"
MEDIA_REQUEST_BYTES = 262144


def _hash(value): return "sha256:" + hashlib.sha256(rfc8785.dumps(value)).hexdigest()
def _time(value): return datetime.fromisoformat(value.replace("Z", "+00:00"))


class MediaRuntimeError(Exception):
    def __init__(self, status, code):
        self.status, self.code = status, code
        super().__init__(code)


class MediaRuntimeExecutor:
    def __init__(self, *, provider: HttpSpeechProvider, validator: CanonicalValidator, key: bytes,
                 configuration_hash: str, physical_binding_hash: str, now: Callable[[], datetime], max_calls=256):
        if type(provider) is not HttpSpeechProvider or not isinstance(key, bytes) or len(key) < 32 or not callable(now) or type(max_calls) is not int or not 1 <= max_calls <= 1024:
            raise ValueError("media_runtime_configuration_invalid")
        validator.validate("Hash", configuration_hash); validator.validate("Hash", physical_binding_hash)
        self._provider, self._validator, self._key, self._now = provider, validator, bytes(key), now
        self._configuration, self._physical = configuration_hash, physical_binding_hash
        self._lock, self._calls, self._dispatches, self._operations, self._keys = Lock(), set(), set(), set(), set()
        self._max_calls = max_calls

    def _admit(self, value):
        self._validator.validate("PlayerMediaRuntimeRequestV1", value)
        auth, data = value["authorization"], value["input"]
        unsigned = {**value, "authorization": {k: v for k, v in auth.items() if k not in ("proof", "requestHash")}}
        expected = base64.urlsafe_b64encode(hmac.digest(self._key, rfc8785.dumps({k: v for k, v in auth.items() if k != "proof"}), "sha256")).rstrip(b"=").decode()
        if not hmac.compare_digest(expected, auth["proof"]) or auth["requestHash"] != _hash(unsigned): raise MediaRuntimeError(403, "DREAMECHO_IDENTITY_FORBIDDEN")
        now, issued, expires = self._now(), _time(auth["issuedAt"]), _time(auth["expiresAt"])
        if not issued <= now < expires or not 0 < (expires - issued).total_seconds() <= 120: raise MediaRuntimeError(403, "DREAMECHO_IDENTITY_FORBIDDEN")
        if (auth["adapterKey"] != "dreamecho_player_media_tts_v1" or auth["providerIdentity"] != self._provider.identity
                or auth["providerModelKey"] != self._provider.config.model or auth["providerProfileKey"] != self._provider.config.provider_profile_key
                or auth["configurationHash"] != self._configuration or auth["physicalBindingHash"] != self._physical
                or auth["taskHash"] != _hash(data["task"]) or auth["sourceManifestHash"] != _hash(data["sourceManifest"])
                or auth["inputHash"] != _hash({"kind": "approved_dialogue", "instruction": data["text"], "referenceSources": []})):
            raise MediaRuntimeError(403, "DREAMECHO_IDENTITY_FORBIDDEN")
        task = data["task"]
        if (task["selection"]["capability"] != "chat_tts" or task["purpose"]["kind"] != "world_derivative"
                or task["inputHash"] != auth["inputHash"] or task["inputCanonicalBytes"] != len(rfc8785.dumps({"kind": "approved_dialogue", "instruction": data["text"], "referenceSources": []}))
                or task["purpose"]["source"]["contentHash"] != data["source"]["deliveryHash"] or task["purpose"]["locale"] != data["locale"]
                or task["purpose"]["sourceRunId"] != data["source"]["sourceRunId"] or task["purpose"]["approvedCueId"] != data["source"]["dialogueCueId"]
                or task["parameters"]["kind"] != "speech" or task["parameters"]["voiceGrantId"] != data["voiceGrantId"]
                or task["parameters"]["mimeType"] != data["mimeType"] or task["parameters"]["maxDurationMs"] != data["maxDurationMs"]):
            raise MediaRuntimeError(403, "DREAMECHO_IDENTITY_FORBIDDEN")
        return auth, data

    def execute(self, raw):
        try:
            if not isinstance(raw, bytes) or not 0 < len(raw) <= MEDIA_REQUEST_BYTES: raise ValueError()
            request = _json(raw); auth, data = self._admit(request)
        except MediaRuntimeError: raise
        except Exception: raise MediaRuntimeError(400, "DREAMECHO_REQUEST_INVALID") from None
        owner, operation = auth["ownerScopeHash"], auth["operationId"]
        call, dispatch, op, key = (owner, auth["providerCallId"]), (owner, auth["dispatchId"]), (owner, operation), (auth["providerIdentity"], auth["providerIdempotencyKey"])
        with self._lock:
            if call in self._calls or dispatch in self._dispatches or op in self._operations or key in self._keys: raise MediaRuntimeError(409, "DREAMECHO_REQUEST_INVALID")
            if len(self._calls) >= self._max_calls: raise MediaRuntimeError(503, "DREAMECHO_SERVICE_UNAVAILABLE")
            self._calls.add(call); self._dispatches.add(dispatch); self._operations.add(op); self._keys.add(key)
        body, content_hash, status, reason = b"", "", "unknown", "transport_unavailable"
        try:
            body, content_hash = self._provider.generate(request)
            if not 0 < len(body) <= MAX_MEDIA_BYTES: raise ValueError()
            status, reason = "proposed", "complete"
        except SpeechObservation as error: status, reason = error.state, error.reason
        except Exception: pass
        result = {"schemaVersion": "1", "status": status, "operationId": operation, "providerCallId": auth["providerCallId"],
                  "requestHash": auth["requestHash"], "configurationHash": self._configuration,
                  "mimeType": data["mimeType"] if status == "proposed" else "", "contentHash": content_hash if status == "proposed" else "",
                  "bodyBase64": base64.b64encode(body).decode() if status == "proposed" else "",
                  "transport": {"operationId": operation, "providerCallId": auth["providerCallId"], "requestHash": auth["requestHash"],
                                "state": "complete" if status == "proposed" else status, "responseHash": content_hash if status == "proposed" else "",
                                "responseBytes": len(body) if status == "proposed" else 0, "mimeType": data["mimeType"] if status == "proposed" else "", "reason": reason}}
        self._validator.validate("PlayerMediaRuntimeResultV1", result)
        return result


@dataclass(frozen=True, repr=False)
class MediaRuntimeHTTPConfig(RuntimeHTTPConfig):
    max_body_bytes: int = MEDIA_REQUEST_BYTES


class _MediaHandler(_RuntimeHandler):
    def _send(self, status, body, content_type):
        if self._response_runtime_version != MEDIA_VERSION:
            return super()._send(status, body, content_type)
        encoded = rfc8785.dumps(body)
        if len(encoded) > 24 * 1024 * 1024:
            self._response_runtime_version = None
            raise BoundaryViolation("media_result_budget")
        self.send_response(status)
        self.send_header("Content-Type", content_type)
        self.send_header("Content-Length", str(len(encoded)))
        self.send_header("Cache-Control", "no-store")
        self.send_header("X-DreamEcho-Request-Id", self._response_request_id)
        self.send_header("X-DreamEcho-Runtime-Result", MEDIA_VERSION)
        if self._response_traceparent is not None:
            self.send_header("traceparent", self._response_traceparent)
        self.send_header("Connection", "close")
        self.end_headers()
        self.wfile.write(encoded)
        self.close_connection = True

    def do_POST(self):
        try:
            self._read_correlation()
            if self.path != MEDIA_PATH: self._problem(404, "DREAMECHO_RESOURCE_NOT_FOUND"); return
            if self.server.config.mode == "production" and not self.connection.getpeercert(binary_form=True): self._problem(401, "DREAMECHO_IDENTITY_UNAUTHENTICATED"); return
            headers = self.headers.get_all("Authorization", [])
            if len(headers) != 1 or not hmac.compare_digest(headers[0].encode(), ("Bearer " + self.server.config.service_bearer).encode()): self._problem(401, "DREAMECHO_IDENTITY_UNAUTHENTICATED"); return
            if self.headers.get_all("X-DreamEcho-Runtime-Result", []) != [MEDIA_VERSION]: raise ValueError()
            lengths = self.headers.get_all("Content-Length", [])
            if self.headers.get_all("Transfer-Encoding", []) or self.headers.get_all("Content-Encoding", []) or len(lengths) != 1 or not lengths[0].isascii() or not lengths[0].isdigit() or not 0 < int(lengths[0]) <= MEDIA_REQUEST_BYTES or self.headers.get_content_type() != "application/json": raise ValueError()
            raw = self.rfile.read(int(lengths[0]))
            if len(raw) != int(lengths[0]): raise ValueError()
            result = self.server.media_executor.execute(raw); self._response_runtime_version = MEDIA_VERSION
            self._send(200, result, "application/json")
        except MediaRuntimeError as error: self._problem(error.status, error.code)
        except (BoundaryViolation, ValueError, TypeError, UnicodeError, TimeoutError, RecursionError): self._problem(400, "DREAMECHO_REQUEST_INVALID")
        except (BrokenPipeError, ConnectionError): self.close_connection = True
        except Exception: self._problem(503, "DREAMECHO_SERVICE_UNAVAILABLE")


def create_media_server(*, config: MediaRuntimeHTTPConfig, provider: HttpSpeechProvider, validator: CanonicalValidator,
                        configuration_hash: str, physical_binding_hash: str, now=lambda: datetime.now(timezone.utc)):
    if type(config) is not MediaRuntimeHTTPConfig or type(provider) is not HttpSpeechProvider: raise ValueError("media_runtime_configuration_invalid")
    # Shared authenticated HTTP/TLS, request deadlines and bounded request slots.
    # The shared development admission must explicitly recognize HttpSpeechProvider.
    tls = _validate_config(config, provider)
    executor = MediaRuntimeExecutor(provider=provider, validator=validator, key=config.authorization_hmac_key,
                                    configuration_hash=configuration_hash, physical_binding_hash=physical_binding_hash,
                                    now=now, max_calls=config.max_provider_calls_per_run)
    server = RuntimeHTTPServer(config, tls, validator, None)
    server.RequestHandlerClass = _MediaHandler; server.media_executor = executor
    return server
