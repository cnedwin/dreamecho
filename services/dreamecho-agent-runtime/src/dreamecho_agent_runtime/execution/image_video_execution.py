"""Separate image/video candidate runtime. Core owns every durable mutation.

Each generation or read-only poll requires its own already-consumed signed Core
grant. No World runCapability, user bearer, URL, database, new charge or fallback
is accepted here. Several attempts may belong to one frozen procurement plan;
the runtime never chooses or authorizes the next one.
"""
from dataclasses import dataclass
from datetime import datetime, timezone
import base64
import hashlib
import hmac
from threading import Lock
from typing import Callable, Mapping

import rfc8785

from dreamecho_agent_runtime.context import BoundaryViolation, CanonicalValidator
from dreamecho_agent_runtime.model_adapters.http_text import _json
from dreamecho_agent_runtime.model_adapters.image_video_execution import HttpImageVideoProvider, ImageVideoObservation
from .http_server import RuntimeHTTPConfig, RuntimeHTTPServer, _RuntimeHandler, _validate_config

IMAGE_VIDEO_PATH = "/internal/dreamecho/v2/image-video-executions"
IMAGE_VIDEO_VERSION = "image-video-v2"
IMAGE_VIDEO_REQUEST_BYTES = 524288
IMAGE_VIDEO_RESULT_BYTES = 24 * 1024 * 1024


def _hash(value): return "sha256:" + hashlib.sha256(rfc8785.dumps(value)).hexdigest()
def _time(value): return datetime.fromisoformat(value.replace("Z", "+00:00"))


class ImageVideoRuntimeError(Exception):
    def __init__(self, status, code):
        self.status, self.code = status, code
        super().__init__(code)


@dataclass(frozen=True, repr=False)
class ImageVideoRuntimeBinding:
    provider: HttpImageVideoProvider
    configuration_hash: str
    physical_binding_hash: str
    deployment_id: str
    deployment_revision: int
    region: str


class ImageVideoRuntimeExecutor:
    def __init__(self, *, bindings: Mapping[str, ImageVideoRuntimeBinding], validator: CanonicalValidator,
                 key: bytes, now: Callable[[], datetime], max_calls=1024):
        if (not isinstance(bindings, Mapping) or not 0 < len(bindings) <= 32 or not isinstance(key, bytes)
                or not 32 <= len(key) <= 64 or not callable(now) or type(max_calls) is not int or not 1 <= max_calls <= 4096):
            raise ValueError("image_video_runtime_configuration_invalid")
        self._bindings = dict(bindings)
        for profile, binding in self._bindings.items():
            if type(binding) is not ImageVideoRuntimeBinding or type(binding.provider) is not HttpImageVideoProvider:
                raise ValueError("image_video_runtime_configuration_invalid")
            if profile != binding.provider.config.provider_profile_key: raise ValueError("image_video_runtime_configuration_invalid")
            validator.validate("Hash", binding.configuration_hash); validator.validate("Hash", binding.physical_binding_hash)
            validator.validate("CapabilityDeploymentIdV2", binding.deployment_id)
            validator.validate("Region", binding.region)
            if type(binding.deployment_revision) is not int or not 1 <= binding.deployment_revision <= 9007199254740991:
                raise ValueError("image_video_runtime_configuration_invalid")
        self._validator, self._key, self._now, self._max_calls = validator, bytes(key), now, max_calls
        self._lock, self._calls, self._dispatches, self._keys = Lock(), set(), set(), set()

    def _admit(self, request):
        self._validator.validate("ImageVideoRuntimeRequestV2", request)
        auth, data = request["authorization"], request["input"]
        binding = self._bindings.get(auth["providerProfileKey"])
        if binding is None: raise ImageVideoRuntimeError(503, "DREAMECHO_SERVICE_UNAVAILABLE")
        unsigned = {**request, "authorization": {k: v for k, v in auth.items() if k not in ("proof", "requestHash")}}
        expected = base64.urlsafe_b64encode(hmac.digest(self._key, rfc8785.dumps({k: v for k, v in auth.items() if k != "proof"}), "sha256")).rstrip(b"=").decode()
        if not hmac.compare_digest(expected, auth["proof"]) or auth["requestHash"] != _hash(unsigned):
            raise ImageVideoRuntimeError(403, "DREAMECHO_IDENTITY_FORBIDDEN")
        now, issued, expires = self._now(), _time(auth["issuedAt"]), _time(auth["expiresAt"])
        if not issued <= now < expires or not 0 < (expires - issued).total_seconds() <= 120:
            raise ImageVideoRuntimeError(403, "DREAMECHO_IDENTITY_FORBIDDEN")
        provider = binding.provider
        role = "PLAYER" if provider.config.capability.startswith("story_") else "AUTHOR"
        if (auth["kind"] != "dreamecho.image_video.consumption.v2" or auth["audience"] != "dreamecho-image-video-runtime"
                or auth["adapterKey"] != "dreamecho_image_video_v2" or auth["requiredRole"] != role
                or auth["capability"] != provider.config.capability or auth["providerIdentity"] != provider.identity
                or auth["providerModelKey"] != provider.config.model
                or auth["configurationHash"] != binding.configuration_hash
                or auth["region"] != binding.region
                or auth["physicalBindingHash"] != binding.physical_binding_hash
                or auth["deploymentId"] != binding.deployment_id or auth["deploymentRevision"] != binding.deployment_revision
                or auth["inputHash"] != _hash(data) or auth["taskHash"] != _hash(request["task"])
                or auth["planHash"] != _hash(request["procurementPlan"])
                or auth["originalInputHash"] != _hash(request["originalInput"])
                or auth["sourceHash"] != _hash(request["provenance"])
                or auth["outputAudienceHash"] != _hash(request["provenance"]["outputAudience"])
                or auth["outputRightsHash"] != request["provenance"]["outputRightsHash"]):
            raise ImageVideoRuntimeError(403, "DREAMECHO_IDENTITY_FORBIDDEN")
        plan = request["procurementPlan"]
        if (plan["ownerScopeHash"] != auth["ownerScopeHash"] or plan["capability"] != auth["capability"]
                or plan["requiredRole"] != role or plan["inputHash"] != auth["originalInputHash"]
                or auth["modelIndex"] >= len(plan["models"])):
            raise ImageVideoRuntimeError(403, "DREAMECHO_IDENTITY_FORBIDDEN")
        model = plan["models"][auth["modelIndex"]]
        if not now < _time(plan["deadlineAt"]) or not now < _time(model["validUntil"]):
            raise ImageVideoRuntimeError(403, "DREAMECHO_IDENTITY_FORBIDDEN")
        if data["kind"] == "generate" and (auth["attemptNumber"] > 1 and not plan["pool"]["explicitBackupConsent"]
                or auth["budgetKind"] == "extra" and plan["pool"]["extraCallLimit"] != 1
                or auth["attemptNumber"] > plan["pool"]["normalCallLimit"] + plan["pool"]["extraCallLimit"]):
            raise ImageVideoRuntimeError(403, "DREAMECHO_IDENTITY_FORBIDDEN")
        for field in ("providerIdentity", "providerProfileKey", "providerModelKey", "configurationHash", "physicalBindingHash", "deploymentId", "deploymentRevision"):
            if model[field] != auth[field]: raise ImageVideoRuntimeError(403, "DREAMECHO_IDENTITY_FORBIDDEN")
        if data["kind"] == "generate":
            if (auth["action"] != "generate" or auth["permission"] != "media.generate"
                    or auth["sourceHash"] != data["sourceHash"] or auth["outputRightsHash"] != data["outputRightsHash"]
                    or request["task"]["selection"]["capability"] != auth["capability"]
                    or request["task"]["parameters"] != data["parameters"]):
                raise ImageVideoRuntimeError(403, "DREAMECHO_IDENTITY_FORBIDDEN")
        elif (auth["action"] != "poll" or auth["permission"] != "media.job.read"
              or auth["providerJobId"] != data["jobId"]
              or auth["originalProviderCallId"] != data["originalProviderCallId"]
              or auth["originalRequestHash"] != data["originalRequestHash"]
              or not 1 <= auth["pollSequence"] <= plan["pool"]["readOnlyPollCallLimit"]):
            raise ImageVideoRuntimeError(403, "DREAMECHO_IDENTITY_FORBIDDEN")
        return auth, data, provider

    def execute(self, raw):
        try:
            if not isinstance(raw, bytes) or not 0 < len(raw) <= IMAGE_VIDEO_REQUEST_BYTES: raise ValueError()
            request = _json(raw); auth, data, provider = self._admit(request)
        except ImageVideoRuntimeError: raise
        except Exception: raise ImageVideoRuntimeError(400, "DREAMECHO_REQUEST_INVALID") from None
        call = (auth["ownerScopeHash"], auth["providerCallId"])
        dispatch = (auth["ownerScopeHash"], auth["dispatchId"])
        key = (auth["providerIdentity"], auth["providerIdempotencyKey"])
        with self._lock:
            if call in self._calls or dispatch in self._dispatches or key in self._keys:
                raise ImageVideoRuntimeError(409, "DREAMECHO_REQUEST_INVALID")
            if len(self._calls) >= self._max_calls: raise ImageVideoRuntimeError(503, "DREAMECHO_SERVICE_UNAVAILABLE")
            self._calls.add(call); self._dispatches.add(dispatch); self._keys.add(key)
        try:
            observed = provider.execute(request)
            if observed["kind"] == "pending":
                output = {"kind": "pending", "providerJobId": observed["jobId"]}
            else:
                output = {"kind": "proposed", "providerJobId": observed["jobId"], "mimeType": observed["mimeType"],
                          "bodyBase64": base64.b64encode(observed["body"]).decode(), "contentHash": observed["contentHash"]}
            transport = {"kind": "observed", "providerResponseHash": observed["providerResponseHash"],
                         "providerResponseBytes": observed["providerResponseBytes"]}
        except ImageVideoObservation as error:
            output, transport = {"kind": "unavailable"}, {"kind": error.state, "reason": error.reason}
        except Exception:
            output, transport = {"kind": "unavailable"}, {"kind": "unknown", "reason": "transport_unavailable"}
        result = {"schemaVersion": "2", "operationId": auth["operationId"], "providerCallId": auth["providerCallId"],
                  "dispatchId": auth["dispatchId"], "requestHash": auth["requestHash"], "planHash": auth["planHash"],
                  "configurationHash": auth["configurationHash"],
                  "action": auth["action"], "output": output, "transport": transport}
        self._validator.validate("ImageVideoRuntimeResultV2", result)
        return result


@dataclass(frozen=True, repr=False)
class ImageVideoRuntimeHTTPConfig(RuntimeHTTPConfig):
    max_body_bytes: int = IMAGE_VIDEO_REQUEST_BYTES
    max_active_requests: int = 2


class _ImageVideoHandler(_RuntimeHandler):
    def _send(self, status, body, content_type):
        if self._response_runtime_version != IMAGE_VIDEO_VERSION: return super()._send(status, body, content_type)
        encoded = rfc8785.dumps(body)
        if len(encoded) > IMAGE_VIDEO_RESULT_BYTES: raise BoundaryViolation("image_video_result_budget")
        self.send_response(status); self.send_header("Content-Type", content_type)
        self.send_header("Content-Length", str(len(encoded))); self.send_header("Cache-Control", "no-store")
        self.send_header("X-DreamEcho-Request-Id", self._response_request_id)
        self.send_header("X-DreamEcho-Runtime-Result", IMAGE_VIDEO_VERSION)
        if self._response_traceparent is not None: self.send_header("traceparent", self._response_traceparent)
        self.send_header("Connection", "close"); self.end_headers(); self.wfile.write(encoded); self.close_connection = True

    def do_POST(self):
        try:
            self._read_correlation()
            if self.path != IMAGE_VIDEO_PATH: self._problem(404, "DREAMECHO_RESOURCE_NOT_FOUND"); return
            if self.server.config.mode == "production" and not self.connection.getpeercert(binary_form=True):
                self._problem(401, "DREAMECHO_IDENTITY_UNAUTHENTICATED"); return
            headers = self.headers.get_all("Authorization", [])
            if len(headers) != 1 or not hmac.compare_digest(headers[0].encode(), ("Bearer " + self.server.config.service_bearer).encode()):
                self._problem(401, "DREAMECHO_IDENTITY_UNAUTHENTICATED"); return
            if self.headers.get_all("X-DreamEcho-Runtime-Result", []) != [IMAGE_VIDEO_VERSION]: raise ValueError()
            lengths = self.headers.get_all("Content-Length", [])
            if (self.headers.get_all("Transfer-Encoding", []) or self.headers.get_all("Content-Encoding", [])
                    or len(lengths) != 1 or not lengths[0].isascii() or not lengths[0].isdigit()
                    or not 0 < int(lengths[0]) <= IMAGE_VIDEO_REQUEST_BYTES or self.headers.get_content_type() != "application/json"):
                raise ValueError()
            raw = self.rfile.read(int(lengths[0]))
            if len(raw) != int(lengths[0]): raise ValueError()
            result = self.server.image_video_executor.execute(raw); self._response_runtime_version = IMAGE_VIDEO_VERSION
            self._send(200, result, "application/json")
        except ImageVideoRuntimeError as error: self._problem(error.status, error.code)
        except (BoundaryViolation, ValueError, TypeError, UnicodeError, TimeoutError, RecursionError): self._problem(400, "DREAMECHO_REQUEST_INVALID")
        except (BrokenPipeError, ConnectionError): self.close_connection = True
        except Exception: self._problem(503, "DREAMECHO_SERVICE_UNAVAILABLE")


def create_image_video_server(*, config: ImageVideoRuntimeHTTPConfig, bindings: Mapping[str, ImageVideoRuntimeBinding],
                              validator: CanonicalValidator, now=lambda: datetime.now(timezone.utc)):
    if type(config) is not ImageVideoRuntimeHTTPConfig: raise ValueError("image_video_runtime_configuration_invalid")
    if type(config.max_active_requests) is not int or not 1 <= config.max_active_requests <= 2:
        raise ValueError("image_video_runtime_configuration_invalid")
    executor = ImageVideoRuntimeExecutor(bindings=bindings, validator=validator, key=config.authorization_hmac_key, now=now)
    if not bindings or any(type(v) is not ImageVideoRuntimeBinding for v in bindings.values()):
        raise ValueError("image_video_runtime_configuration_invalid")
    if config.mode == "production" and any(v.provider.development_only for v in bindings.values()):
        raise ValueError("image_video_runtime_configuration_invalid")
    if config.mode == "development-loopback" and any(not v.provider.config.development_loopback for v in bindings.values()):
        raise ValueError("image_video_runtime_configuration_invalid")
    # Shared TLS/body/deadline/request-slot policy gains only a precise type
    # admission for this explicit configured adapter via Root's shared delta.
    tls = _validate_config(config, next(iter(bindings.values())).provider)
    server = RuntimeHTTPServer(config, tls, validator, None)
    server.RequestHandlerClass = _ImageVideoHandler; server.image_video_executor = executor
    return server
