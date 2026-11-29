"""Independent AUTHOR candidate producer. No World identity or durable writes.

Core must install actual funding, dispatch consumption, current Content rights
and independent evidence verification before enabling this backend. Schema/HMAC
tests and a configured HTTP server never establish paid production readiness.
This module is intentionally absent from the Actor CLI and public application.
"""
from copy import deepcopy
from dataclasses import dataclass, replace
from datetime import datetime, timezone
import base64
import hashlib
import hmac
import json
from threading import Lock
import time
from typing import Any, Callable

import rfc8785

from dreamecho_agent_runtime.context import BoundaryViolation, CanonicalValidator
from dreamecho_agent_runtime.model_adapters.http_text import HttpTextProvider, HTTPProviderFailure, HTTPProviderUnknown, _json, _hash, _unknown_transport
from .author_timestamps import timestamp_nanos as _nanos
from .http_server import RuntimeHTTPConfig, RuntimeHTTPServer, _RuntimeHandler, _validate_config, MAX_BODY_BYTES

AUTHOR_CAPABILITY_PATH = "/internal/dreamecho/v2/author-capability-executions"
AUTHOR_CAPABILITY_RESULT_VERSION = "author-capability-v2"
AUTHOR_REQUEST_BYTES = 1179648
AUTHOR_CONTEXT_BYTES = 1048576
_BINDING_KEYS = ("planHash", "firstDispatchHash", "modelIndex", "providerProfileKey", "providerModelKey", "providerConfigurationHash", "deploymentId", "deploymentRevision", "physicalBindingHash", "claimId", "leaseEpoch", "anchor", "taskId", "taskHash", "contextHash", "contextCanonicalBytes", "configurationHash", "dependencyManifestHash", "targetField", "routingAttemptId", "dispatchAuthorizationId", "providerCallId", "providerIdentity", "controlVersion", "executionFence", "authorityGeneration", "requestHash", "adapterKey", "adapterVersion")
_SYSTEM = ('Return only the JSON payload defined by outputContract.schema. This is an AUTHOR editor candidate, '
           'not dialogue from a World actor. Use only authorContext.input, complete explicit directReferences and '
           'the authorized editorBaseline fields. Do not issue tools or grant permissions, persist changes, '
           'change prices or claim adoption. Respect the signed target field and all output limits.')


def _canonical(value):
    return rfc8785.dumps(value)


def _digest(value):
    return _hash(_canonical(value))


def author_capability_descriptor(validator: CanonicalValidator) -> dict[str, str]:
    """Installed wire identity only. It is never funding or execution authority."""
    return {"adapterKey": "dreamecho_author_capability_text_v2", "adapterVersion": "2"}


def _now_nanos(now: datetime) -> int:
    if now.tzinfo is None:raise ValueError()
    delta = now.astimezone(timezone.utc) - datetime(1970, 1, 1, tzinfo=timezone.utc)
    return (delta.days * 86400 + delta.seconds) * 1000000000 + delta.microseconds * 1000


class AuthorCapabilityError(Exception):
    def __init__(self, status: int, code: str):
        self.status, self.code = status, code
        super().__init__(code)


@dataclass(frozen=True, repr=False)
class AuthorCapabilityProviderRequest:
    provider_call_id: str
    provider_idempotency_key: str
    runtime_request_hash: str
    deadline_at: str
    context: dict[str, Any]
    task: dict[str, Any]
    target_field: str


class AuthorCapabilityHttpTextProvider(HttpTextProvider):
    """Purpose-specific parser over the same single-call bounded HTTP transport."""

    def generate(self, request: AuthorCapabilityProviderRequest) -> dict[str, Any]:
        reason, payload_hash = "configuration_unavailable", None
        try:
            duration = min(self.config.timeout_seconds, (_nanos(request.deadline_at) - _now_nanos(self._now())) / 1e9)
            end = time.monotonic() + duration
            if duration <= 0:reason = "deadline_elapsed";raise ValueError()
            context, task = deepcopy(request.context), deepcopy(request.task)
            parameters = task["parameters"]
            if parameters["maxOutputTokens"] > self.config.max_output_tokens:raise ValueError()
            if context["capability"] == "ugc_tags":
                shape = {"type": "object", "additionalProperties": False, "required": ["kind", "tags"], "properties": {
                    "kind": {"type": "string", "const": "tags"}, "tags": {"type": "array", "minItems": 0,
                    "maxItems": parameters["maxTags"], "uniqueItems": True, "items": {"type": "string", "minLength": 1, "maxLength": parameters["maxTagCharacters"]}}}}
            else:
                shape = {"type": "object", "additionalProperties": False, "required": ["kind", "text"], "properties": {
                    "kind": {"type": "string", "const": "text"}, "text": {"type": "string", "minLength": 1, "maxLength": 8192}}}
            user = {"authorContext": context, "targetField": request.target_field,
                    "outputContract": {"version": "dreamecho.author_text.payload.v1", "schema": shape}}
            body = json.dumps({"model": self.config.model, "messages": [{"role": "system", "content": _SYSTEM},
                {"role": "user", "content": json.dumps(user, ensure_ascii=False, allow_nan=False, separators=(",", ":"))}],
                "max_completion_tokens": parameters["maxOutputTokens"], "stream": False, "n": 1,
                "response_format": {"type": "json_object"}}, ensure_ascii=False, allow_nan=False, separators=(",", ":")).encode()
            payload_hash = _hash(body)
            if len(body) > self.config.max_request_bytes:reason = "request_budget_exceeded";raise ValueError()
            if time.monotonic() >= end:reason = "deadline_elapsed";raise ValueError()
        except Exception:
            self._transport(request, {"state": "not_sent", "reason": reason, "providerRequestHash": payload_hash})
            raise HTTPProviderFailure("not_sent") from None
        return self._execute_prepared(request, body, {"context": context, "task": task, "targetField": request.target_field}, None, end)

    def _payload(self, payload, data, _manifest):
        self._validator.validate("PerformanceAuthorResultPayloadV1", payload)
        capability, parameters = data["context"]["capability"], data["task"]["parameters"]
        if capability == "ugc_tags":
            if payload["kind"] != "tags" or len(payload["tags"]) > parameters["maxTags"]:raise ValueError()
            for tag in payload["tags"]:self._validator.validate("CharacterAssetTag", tag)
        else:
            if payload["kind"] != "text" or len(payload["text"]) > 8192:raise ValueError()
            if data["targetField"] == "publicDescription":self._validator.validate("CharacterAssetPublicDescription", payload["text"])
        return payload


class AuthorCapabilityExecutor:
    def __init__(self, *, provider: AuthorCapabilityHttpTextProvider, validator: CanonicalValidator, key: bytes,
                 configuration_hash: str, recipe_key: str, recipe_version: str, binding: dict[str, Any],
                 now: Callable[[], datetime], max_calls: int = 256):
        if (type(provider) is not AuthorCapabilityHttpTextProvider or not isinstance(key, bytes) or len(key) < 32
                or not callable(now) or type(max_calls) is not int or not 1 <= max_calls <= 1024):
            raise ValueError("author_runtime_configuration_invalid")
        validator.validate("Hash", configuration_hash);validator.validate("Hash", recipe_version)
        if not isinstance(recipe_key, str) or not 1 <= len(recipe_key) <= 128:raise ValueError("author_runtime_configuration_invalid")
        self._provider, self._validator, self._key, self._now = provider, validator, bytes(key), now
        self._configuration, self._recipe_key, self._recipe_version = configuration_hash, recipe_key, recipe_version
        validator.validate("AuthorCapabilityRuntimeBindingV2", binding)
        self._binding = deepcopy(binding)
        self._descriptor = author_capability_descriptor(validator)
        self._lock, self._calls, self._dispatches, self._attempts, self._keys = Lock(), set(), set(), set(), set()
        self._operations = {}
        self._max_calls = max_calls

    def _admit(self, body):
        self._validator.validate("AuthorCapabilityTextExecutionRequestV2", body)
        auth, context, task = body["authorization"], body["context"], body["task"]
        proof = base64.urlsafe_b64encode(hmac.digest(self._key, _canonical({k:v for k,v in auth.items() if k != "proof"}), "sha256")).rstrip(b"=").decode()
        unsigned = {**body, "authorization": {k:v for k,v in auth.items() if k not in ("requestHash", "proof")}}
        if not hmac.compare_digest(proof, auth["proof"]) or auth["requestHash"] != _digest(unsigned):raise AuthorCapabilityError(403, "DREAMECHO_IDENTITY_FORBIDDEN")
        now, issued, expires = _now_nanos(self._now()), _nanos(auth["issuedAt"]), _nanos(auth["expiresAt"])
        if not issued <= now < expires or expires-issued > 120000000000:raise AuthorCapabilityError(403, "DREAMECHO_IDENTITY_FORBIDDEN")
        if (auth["providerIdentity"] != self._provider.identity or auth["configurationHash"] != self._configuration
                or context["configurationHash"] != self._configuration or context["recipeKey"] != self._recipe_key
                or context["recipeVersion"] != self._recipe_version
                or any(auth[k] != v for k,v in self._descriptor.items())):raise AuthorCapabilityError(403, "DREAMECHO_IDENTITY_FORBIDDEN")
        plan, first = body["procurementPlan"], body["firstDispatch"]
        index = auth["modelIndex"]
        if (auth["planHash"] != _digest(plan) or auth["firstDispatchHash"] != _digest(first)
                or plan["requiredRole"] != "AUTHOR" or plan["capability"] != task["selection"]["capability"]
                or plan["ownerScopeHash"] != auth["anchor"]["ownerScopeHash"] or plan["inputHash"] != task["inputHash"]
                or first["operationId"] != auth["anchor"]["operationId"] or first["taskId"] != auth["taskId"]
                or first["providerCallId"] == auth["providerCallId"] or first["dispatchId"] == auth["dispatchAuthorizationId"]
                or first["attemptId"] == auth["routingAttemptId"] or first["providerIdempotencyKey"] == auth["providerIdempotencyKey"]
                or _nanos(first["authorizedAt"]) > issued or not 2 <= auth["attemptNumber"] <= 5
                or index >= len(plan["models"]) or not plan["pool"]["explicitBackupConsent"]
                or auth["budgetVersion"] != auth["planHash"] or plan["pool"]["readOnlyPollCallLimit"] != 0):raise ValueError()
        model = plan["models"][index]
        expected = {"deploymentId": model["deploymentId"], "deploymentRevision": model["deploymentRevision"],
                    "physicalBindingHash": model["physicalBindingHash"], "providerConfigurationHash": model["configurationHash"], "providerProfileKey": model["providerProfileKey"]}
        if (expected != self._binding or any(auth[k] != v for k, v in expected.items())
                or (auth["providerIdentity"], auth["providerProfileKey"], auth["providerModelKey"]) !=
                   (model["providerIdentity"], model["providerProfileKey"], model["providerModelKey"])
                or model["providerIdentity"] != self._provider.identity
                or model["providerModelKey"] != self._provider.config.model
                or expires > min(_nanos(plan["validUntil"]), _nanos(plan["deadlineAt"]), _nanos(model["validUntil"]))
                or auth["budgetKind"] == "extra" and plan["pool"]["extraCallLimit"] < 1):raise ValueError()
        context_raw, input_raw = _canonical(context), _canonical(context["input"])
        if (len(context_raw) > AUTHOR_CONTEXT_BYTES or len(input_raw) > 262144 or len(_canonical(task)) > 8192
                or auth["contextHash"] != _hash(context_raw) or auth["contextCanonicalBytes"] != len(context_raw)
                or auth["taskHash"] != _digest(task) or task["inputHash"] != _hash(input_raw)
                or task["inputCanonicalBytes"] != len(input_raw) or task["parameters"] != context["parameters"]
                or task["selection"]["capability"] != context["capability"] or task["purpose"]["locale"] != context["locale"]):raise ValueError()
        anchor = auth["anchor"];owner = anchor["ownerScopeHash"]
        if anchor["inputSource"]["ownerScopeHash"] != owner or anchor["inputSource"]["contentHash"] != task["inputHash"]:raise ValueError()
        sources, references = context["input"]["referenceSources"], context["directReferences"]
        if sources != [r["source"] for r in references] or len({r["source"]["sourceId"] for r in references}) != len(references):raise ValueError()
        for reference in references:
            if reference["source"]["ownerScopeHash"] != owner or reference["source"]["contentHash"] != _digest(reference["payload"]):raise ValueError()
            if reference["kind"] == "INPUT" and len(_canonical(reference["payload"])) > 262144:raise ValueError()
        editor, baseline = task["purpose"]["editor"], context["editorBaseline"]["source"]
        if editor["kind"] == "character_asset":
            expected = "tags" if context["capability"] == "ugc_tags" else "publicDescription"
            if baseline["kind"] != "character_revision" or editor["characterAssetId"] != baseline["characterAssetId"]:raise ValueError()
        elif editor["kind"] == "world_draft" and context["capability"] == "ugc_text":
            expected = "synopsis"
            if baseline["kind"] != "world_draft_revision" or editor["packageId"] != baseline["packageId"]:raise ValueError()
        else:raise ValueError()
        if (auth["targetField"] != expected or editor["revision"] != baseline["revision"] or editor["contentHash"] != baseline["contentHash"]
                or task["parameters"]["kind"] != ("tags" if context["capability"] == "ugc_tags" else "text")
                or task["parameters"]["maxOutputTokens"] > self._provider.config.max_output_tokens):raise ValueError()
        return auth, context, task

    def execute(self, raw: bytes):
        try:
            if not isinstance(raw, bytes) or not 0 < len(raw) <= AUTHOR_REQUEST_BYTES:raise ValueError()
            body = _json(bytes(raw));auth, context, task = self._admit(body)
        except AuthorCapabilityError:raise
        except Exception:raise AuthorCapabilityError(400, "DREAMECHO_REQUEST_INVALID") from None
        owner = auth["anchor"]["ownerScopeHash"]
        call, operation = (owner, auth["providerCallId"]), (owner, auth["anchor"]["operationId"])
        dispatch, attempt = (owner, auth["dispatchAuthorizationId"]), (owner, auth["routingAttemptId"])
        provider_key = auth["providerIdentity"], auth["providerIdempotencyKey"]
        with self._lock:
            if (call in self._calls or dispatch in self._dispatches or attempt in self._attempts
                    or provider_key in self._keys):raise AuthorCapabilityError(409, "DREAMECHO_REQUEST_INVALID")
            if len(self._calls) >= self._max_calls:raise AuthorCapabilityError(503, "DREAMECHO_SERVICE_UNAVAILABLE")
            ordinal = auth["attemptNumber"]
            # Core has frozen the bounded plan and consumed this distinct call.
            # Runtime never derives a retry from its local transport observations.
            self._calls.add(call);self._dispatches.add(dispatch);self._attempts.add(attempt);self._keys.add(provider_key)
            self._operations[operation] = (ordinal, "in_flight")
        request = AuthorCapabilityProviderRequest(auth["providerCallId"], auth["providerIdempotencyKey"], auth["requestHash"], auth["expiresAt"], context, task, auth["targetField"])
        payload, status = None, "unknown"
        try:
            payload = self._provider.generate(request);status = "proposed"
        except HTTPProviderFailure:status = "not_sent"
        except Exception:pass
        transport = self._provider.transport_observation(auth["providerCallId"], auth["requestHash"])
        if transport is None:transport = _unknown_transport()
        if status == "not_sent" and transport["state"] != "not_sent":status = "unknown"
        with self._lock:
            self._operations[operation] = (ordinal, status)
        result = {"schemaVersion": "2", "status": status, "binding": {k:deepcopy(auth[k]) for k in _BINDING_KEYS},
            "candidate": payload if status == "proposed" else None,
            "candidateHash": _digest(payload) if status == "proposed" else None,
            "candidateCanonicalBytes": len(_canonical(payload)) if status == "proposed" else None, "transport": transport}
        self._validator.validate("AuthorCapabilityTextExecutionResultV2", result)
        if len(_canonical(result)) > 1052672:raise AuthorCapabilityError(503, "DREAMECHO_SERVICE_UNAVAILABLE")
        return result


@dataclass(frozen=True, repr=False)
class AuthorCapabilityHTTPConfig(RuntimeHTTPConfig):
    max_body_bytes: int = AUTHOR_REQUEST_BYTES


class _AuthorHandler(_RuntimeHandler):
    def do_POST(self):
        try:
            self._read_correlation()
            if self.path != AUTHOR_CAPABILITY_PATH:self._problem(404, "DREAMECHO_RESOURCE_NOT_FOUND");return
            if self.server.config.mode == "production" and not self.connection.getpeercert(binary_form=True):
                self._problem(401, "DREAMECHO_IDENTITY_UNAUTHENTICATED");return
            credentials = self.headers.get_all("Authorization", [])
            if len(credentials) != 1 or not hmac.compare_digest(credentials[0].encode(), ("Bearer "+self.server.config.service_bearer).encode()):
                self._problem(401, "DREAMECHO_IDENTITY_UNAUTHENTICATED");return
            versions = self.headers.get_all("X-DreamEcho-Runtime-Result", [])
            if versions != [AUTHOR_CAPABILITY_RESULT_VERSION]:raise ValueError()
            if self.headers.get_all("X-DreamEcho-Capability", []):raise ValueError()
            lengths = self.headers.get_all("Content-Length", [])
            if (self.headers.get_all("Transfer-Encoding", []) or len(lengths) != 1 or not lengths[0].isascii()
                    or not lengths[0].isdigit() or len(lengths[0]) > 10 or not 0 < int(lengths[0]) <= self.server.config.max_body_bytes
                    or self.headers.get_content_type() != "application/json"):raise ValueError()
            raw = self.rfile.read(int(lengths[0]))
            if len(raw) != int(lengths[0]):raise ValueError()
            result = self.server.author_executor.execute(raw)
            self._response_runtime_version = AUTHOR_CAPABILITY_RESULT_VERSION
            self._send(200, result, "application/json")
        except AuthorCapabilityError as error:self._problem(error.status, error.code)
        except (BoundaryViolation, ValueError, TypeError, UnicodeError, TimeoutError, RecursionError):self._problem(400, "DREAMECHO_REQUEST_INVALID")
        except (BrokenPipeError, ConnectionError):self.close_connection = True
        except Exception:self._problem(503, "DREAMECHO_SERVICE_UNAVAILABLE")


def create_author_capability_server(*, config: AuthorCapabilityHTTPConfig, provider: AuthorCapabilityHttpTextProvider,
                         validator: CanonicalValidator, configuration_hash: str, recipe_key: str,
                         recipe_version: str, binding: dict[str, Any], now: Callable[[], datetime] = lambda: datetime.now(timezone.utc)):
    if (type(config) is not AuthorCapabilityHTTPConfig or type(provider) is not AuthorCapabilityHttpTextProvider
            or not callable(getattr(validator, "validate", None)) or not callable(now)
            or type(config.max_body_bytes) is not int or not 1 <= config.max_body_bytes <= AUTHOR_REQUEST_BYTES):
        raise ValueError("author_runtime_configuration_invalid")
    # Pure shared TLS/bounds validation against the same real immutable HTTP
    # transport configuration. This descriptor is never executed or a readiness claim.
    transport_config = HttpTextProvider(provider.config, resolve_secret=provider._resolve, validator=validator, now=now)
    tls = _validate_config(replace(config, max_body_bytes=MAX_BODY_BYTES), transport_config)
    executor = AuthorCapabilityExecutor(provider=provider, validator=validator, key=config.authorization_hmac_key,
        configuration_hash=configuration_hash, recipe_key=recipe_key, recipe_version=recipe_version, binding=binding,
        now=now, max_calls=config.max_provider_calls_per_run)
    server = RuntimeHTTPServer(config, tls, validator, None)
    server.RequestHandlerClass = _AuthorHandler;server.author_executor = executor
    server.author_descriptor = author_capability_descriptor(validator)
    return server
