"""One bounded TEXT HTTP call over Core-authorized input. Never a business writer.

This adapter has no retry, route selection, grant minting or cost authority. A
timeout or malformed response after send is unknown even if no output arrived.
Endpoints and credentials are explicit injected configuration; no environment
proxy, redirects, default endpoint or default supplier key are consulted.
"""
from copy import deepcopy
from dataclasses import dataclass
from datetime import datetime, timezone
import http.client
import hashlib
import ipaddress
import json
import math
import re
import ssl
from threading import BoundedSemaphore, Event, Lock, Thread
import time
from typing import Any, Callable, Mapping
from urllib.parse import urlsplit

from dreamecho_agent_runtime.agents.validation import validate_items
from dreamecho_agent_runtime.context import CanonicalValidator
from .provider import ProviderFailure, ProviderRequest
from .persona_generation import build_private_result
from . import model_content_v2
from .relationship_learning import enabled as relationship_enabled, validate_output as validate_relationship_output

_MAX_SAFE = 9007199254740991
_SYSTEM = ('Return only a JSON object with the single field "items", an array of '
           'dialogue objects matching the supplied versioned outputContract JSON Schema. '
           'Every required field and authorized constant is specified in outputContract. Use only the supplied authorized context, '
           'exact speaker, outputAudience and contributionManifest. Do not issue tools, '
           'grant permissions, change prices, or claim durable world mutations.')


def _system_prompt(user):
    version = user["outputContract"]["version"]
    if version == "dreamecho.world_text.content_only.v2":
        return "Return only JSON matching outputContract. Provide dialogue text only, without speaker, audience, source, or authority fields. If private candidates are allowed, use only supplied complete public evidence group IDs; do not infer real account preferences or include private facts. If no evidence groups are eligible, return an empty privatePersonaCandidates array."
    if version == "dreamecho.world_text.dialogue.v1":
        return _SYSTEM
    if version == "dreamecho.world_text.persona_learning.v1":
        return "Return only JSON matching outputContract. Produce dialogue and at most one private current_goal candidate from supplied public evidence only; do not infer account preferences."
    return "Return only JSON matching outputContract: at least one dialogue and at most one l5_relationship memory candidate, using only complete supplied public evidence groups and their exact source union. Do not infer account preferences or include private facts."

class HTTPProviderFailure(ProviderFailure):
    """Known no-send or independently verified terminal non-execution."""
    def __init__(self, execution_kind: str):
        self.execution_kind = execution_kind
        super().__init__("http_text_" + execution_kind)


class HTTPProviderUnknown(RuntimeError):
    execution_kind = "unknown"
    def __init__(self):
        super().__init__("http_text_outcome_unknown")


@dataclass(frozen=True, repr=False)
class HttpTextConfig:
    provider_identity: str
    endpoint: str
    model: str
    credential_reference: str
    max_output_tokens: int
    timeout_seconds: float
    max_request_bytes: int = 1048576
    max_response_bytes: int = 262144
    max_in_flight: int = 16
    development_loopback: bool = False
    response_contract: str = "legacy_v1"


def _text(value: Any, maximum: int) -> bool:
    return (isinstance(value, str) and 1 <= len(value.encode("utf-8")) <= maximum
            and value == value.strip() and all(32 <= ord(c) < 127 for c in value))


def _integer(value: Any, minimum: int, maximum: int) -> bool:
    return type(value) is int and minimum <= value <= maximum


def _closed(value: Any, fields: set[str]) -> bool:
    return type(value) is dict and set(value) == fields


def _known(value: Any, required: set[str], optional: set[str]) -> bool:
    return type(value) is dict and required <= set(value) <= required | optional


def _hash(raw: bytes) -> str:
    return "sha256:" + hashlib.sha256(raw).hexdigest()


def _unknown_transport(request_hash=None, *, observed=b"", reason="transport_error"):
    return {"state": "unknown", "outputState": "partial" if observed else "unknown",
            "providerRequestHash": request_hash, "observedResponseBytesHash": _hash(observed) if observed else None,
            "observedResponseBytes": len(observed), "reason": reason}


def _usage(value):
    if value is None:
        return {"kind": "absent"}
    counts = {"prompt_tokens", "completion_tokens", "total_tokens"}
    if (not _known(value, counts, {"prompt_tokens_details", "completion_tokens_details"})
            or any(not _integer(value[k], 0, _MAX_SAFE) for k in counts)
            or value["prompt_tokens"] + value["completion_tokens"] != value["total_tokens"]):
        raise ValueError()
    details = (("prompt_tokens_details", {"audio_tokens", "cache_write_tokens", "cached_tokens", "image_tokens", "text_tokens"}, "prompt_tokens"),
               ("completion_tokens_details", {"accepted_prediction_tokens", "audio_tokens", "reasoning_tokens", "rejected_prediction_tokens", "text_tokens"}, "completion_tokens"))
    for name, allowed, total in details:
        if name in value and (not _known(value[name], set(), allowed)
                or any(not _integer(v, 0, value[total]) for v in value[name].values())
                or any(value[name].get(k, 0) != 0 for k in ("audio_tokens", "image_tokens"))):
            raise ValueError()
    return {"kind": "reported", "inputTokens": value["prompt_tokens"], "outputTokens": value["completion_tokens"],
            "totalTokens": value["total_tokens"], "cachedInputTokens": value.get("prompt_tokens_details", {}).get("cached_tokens")}


class PersonaProviderResult(list):
    def __init__(self, items, private_result):
        super().__init__(items)
        self.private_persona_result = private_result


def _output_contract(context, manifest, response_contract="legacy_v1"):
    if response_contract == "content_only_v2":
        if relationship_enabled(context):
            raise ValueError("content_only_v2_relationship_unsupported")
        return model_content_v2.output_contract(context)
    contract = {"version": "dreamecho.world_text.dialogue.v1", "schema": {
        "type": "object", "additionalProperties": False, "required": ["items"], "properties": {"items": {
            "type": "array", "minItems": 1, "maxItems": 32, "items": {
                "type": "object", "additionalProperties": False,
                "required": ["kind", "speakerCharacterId", "text", "audience", "sourceManifest"],
                "properties": {"kind": {"type": "string", "const": "dialogue"},
                    "speakerCharacterId": {"type": "string", "const": context["readScope"]["observerCharacterId"]},
                    "text": {"type": "string", "minLength": 1, "maxLength": 8192},
                    "audience": {"const": context["outputAudience"]}, "sourceManifest": {"const": manifest}}}}}}}
    if "personaLearning" in context:
        contract["version"] = "dreamecho.world_text.persona_learning.v1"
        schema = contract["schema"]
        schema["required"].append("privatePersonaCandidates")
        schema["properties"]["privatePersonaCandidates"] = {"type": "array", "maxItems": 1,
            "items": {"type": "object", "additionalProperties": False,
                "required": ["kind", "facet", "value", "supportingEvidence", "counterEvidence", "sourceManifest"],
                "properties": {"kind": {"const": "story_persona_candidate"}, "facet": {"const": "current_goal"},
                    "value": {"type": "object", "additionalProperties": False, "required": ["kind", "text"],
                        "properties": {"kind": {"const": "text"}, "text": {"type": "string", "minLength": 1, "maxLength": 512}}},
                    "supportingEvidence": {"type": "array", "minItems": 1, "maxItems": 32, "uniqueItems": True, "items": {"enum": [g["groupId"] for g in context["publicEvidenceGroups"]]}},
                    "counterEvidence": {"type": "array", "minItems": 0, "maxItems": 32, "uniqueItems": True, "items": {"enum": [g["groupId"] for g in context["publicEvidenceGroups"]]}},
                    "sourceManifest": {"type": "object"}}}}
        if not context['publicEvidenceGroups']:
            schema['properties']['privatePersonaCandidates'] = {'type': 'array', 'maxItems': 0, 'items': False}
    elif relationship_enabled(context):
        items = contract["schema"]["properties"]["items"]
        dialogue = items["items"]
        candidate = {"type": "object", "additionalProperties": False,
            "required": ["kind", "layer", "observerCharacterId", "summary", "evidenceGroupIds", "sourceManifest"],
            "properties": {"kind": {"const": "memory_candidate"}, "layer": {"const": "l5_relationship"},
                "observerCharacterId": {"const": context["readScope"]["observerCharacterId"]},
                "summary": {"type": "string", "minLength": 1, "maxLength": 4096},
                "evidenceGroupIds": {"type": "array", "minItems": 1, "maxItems": 16, "uniqueItems": True,
                    "items": {"enum": [g["groupId"] for g in context["publicEvidenceGroups"]]}},
                "sourceManifest": {"type": "object"}}}
        items["items"] = {"oneOf": [dialogue, candidate if context["publicEvidenceGroups"] else False]}
        contract["version"] = "dreamecho.world_text.relationship_learning.v2"
    return contract


def _json(raw: bytes) -> Any:
    def pairs(values):
        out = {}
        for key, value in values:
            if key in out:
                raise ValueError()
            out[key] = value
        return out
    def integer(value):
        number = int(value)
        if abs(number) > _MAX_SAFE:
            raise ValueError()
        return number
    def no_float(value):
        raise ValueError()
    value = json.loads(raw.decode("utf-8", errors="strict"), object_pairs_hook=pairs,
                       parse_int=integer, parse_float=no_float, parse_constant=no_float)
    stack, count = [(value, 0)], 0
    while stack:
        item, depth = stack.pop(); count += 1
        if depth > 64 or count > 20000:
            raise ValueError()
        if isinstance(item, str):
            item.encode("utf-8", errors="strict")
        elif isinstance(item, dict):
            for key, child in item.items():
                key.encode("utf-8", errors="strict"); stack.append((child, depth + 1))
        elif isinstance(item, list):
            stack.extend((child, depth + 1) for child in item)
    return value


class HttpTextProvider:
    text_observation_supported = True
    persona_result_supported = True
    def __init__(self, config: HttpTextConfig, *, resolve_secret: Callable[[str], str],
                 validator: CanonicalValidator,
                 now: Callable[[], datetime] = lambda: datetime.now(timezone.utc),
                 verified_rejection: Callable[[int, Mapping[str, str], bytes, str, str], bool] | None = None):
        if type(config) is not HttpTextConfig:
            raise ValueError("http_text_configuration_invalid")
        try:
            parsed = urlsplit(config.endpoint)
            loopback = ipaddress.ip_address(parsed.hostname or "").is_loopback
        except ValueError:
            loopback = False
            try:
                parsed = urlsplit(config.endpoint)
            except (ValueError, TypeError):
                raise ValueError("http_text_configuration_invalid") from None
        try:
            valid = (type(config) is HttpTextConfig and type(config.development_loopback) is bool
                and config.response_contract in ("legacy_v1", "content_only_v2")
                and re.fullmatch(r"http-text:[0-9a-f]{64}", config.provider_identity) is not None
                and _text(config.endpoint, 4096) and _text(config.model, 256)
                and _text(config.credential_reference, 256) and not parsed.username and not parsed.password
                and not parsed.query and not parsed.fragment and parsed.hostname is not None
                and parsed.port != 0 and (parsed.scheme == "https" or
                    (parsed.scheme == "http" and config.development_loopback and loopback))
                and (not config.development_loopback or loopback)
                and _integer(config.max_output_tokens, 1, 131072)
                and _integer(config.max_request_bytes, 1, 1048576)
                and _integer(config.max_response_bytes, 1, 1048576)
                and _integer(config.max_in_flight, 1, 64)
                and type(config.timeout_seconds) in (int, float) and math.isfinite(config.timeout_seconds)
                and 0 < config.timeout_seconds <= 120 and callable(resolve_secret)
                and callable(now) and callable(getattr(validator, "validate", None))
                and (verified_rejection is None or callable(verified_rejection)))
        except (ValueError, TypeError, UnicodeError, AttributeError):
            valid = False
        if not valid:
            raise ValueError("http_text_configuration_invalid")
        self.config, self.identity = config, config.provider_identity
        self.development_only = config.development_loopback
        self._url, self._resolve, self._validator, self._now = parsed, resolve_secret, validator, now
        self._verified_rejection = verified_rejection
        self._slots = BoundedSemaphore(config.max_in_flight)
        self._observations_lock = Lock()
        # Metadata only, bounded by admitted concurrent calls. No supplier bodies or secrets.
        self._observations: dict[str, dict[str, Any]] = {}
        self._transports: dict[tuple[str, str | None], dict[str, Any]] = {}

    def transport_observation(self, provider_call_id: str, runtime_request_hash: str | None) -> dict[str, Any] | None:
        with self._observations_lock:
            value = self._transports.get((provider_call_id, runtime_request_hash))
            return deepcopy(value) if value is not None else None

    def _transport(self, request, value):
        key = request.provider_call_id, request.runtime_request_hash
        with self._observations_lock:
            if key not in self._transports and len(self._transports) >= 256:
                del self._transports[next(iter(self._transports))]
            self._transports[key] = deepcopy(value)

    def observation(self, provider_call_id: str) -> dict[str, Any] | None:
        """Local transport metadata, never verified provider execution/cost evidence."""
        with self._observations_lock:
            value = self._observations.get(provider_call_id)
            return deepcopy(value) if value is not None else None

    def _observe(self, call: str, transport: str, usage: dict[str, int] | None = None):
        with self._observations_lock:
            if call not in self._observations and len(self._observations) >= 256:
                del self._observations[next(iter(self._observations))]
            self._observations[call] = {"transport": transport, "usage": deepcopy(usage)}

    def generate(self, request: ProviderRequest) -> list[dict[str, Any]]:
        failure_reason, request_hash = "configuration_unavailable", None
        try:
            if not isinstance(request.deadline_at, str) or not re.fullmatch(
                    r"[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(?:\.[0-9]{1,9})?Z", request.deadline_at):
                raise ValueError()
            remaining = (datetime.fromisoformat(request.deadline_at.replace("Z", "+00:00")) - self._now()).total_seconds()
            duration = min(self.config.timeout_seconds, remaining)
            end = time.monotonic() + duration
            if duration <= 0:
                failure_reason = "deadline_elapsed"
            if duration <= 0 or not _text(request.provider_call_id, 256) or not _text(request.provider_idempotency_key, 256):
                raise ValueError()
            output_limit = self.config.max_output_tokens if request.max_output_tokens is None else request.max_output_tokens
            if not _integer(output_limit, 1, self.config.max_output_tokens):
                failure_reason = "request_budget_exceeded"
                raise ValueError()
            # Detached snapshots; callers/provider code cannot alter already admitted input.
            if any(v is not None and (not isinstance(v, str) or len(v) > self.config.max_request_bytes)
                   for v in (request.context_json, request.execution_manifest_json, request.working_intent_json)):
                failure_reason = "request_budget_exceeded"
                raise ValueError()
            context = _json(request.context_json.encode("utf-8"))
            manifest = (_json(request.execution_manifest_json.encode("utf-8"))
                        if request.execution_manifest_json is not None else deepcopy(context["sourceManifest"]))
            working = _json(request.working_intent_json.encode("utf-8")) if request.working_intent_json is not None else None
            self._validator.validate("ContextPack", context)
            self._validator.validate("SourceManifest", manifest)
            if "personaLearning" in context:
                if request.max_output_tokens is None or output_limit < 2048 or relationship_enabled(context):
                    failure_reason = "request_budget_exceeded"
                    raise ValueError()
                build_private_result(self._validator, context, [])
            if relationship_enabled(context) and self.config.response_contract == "content_only_v2":
                raise ValueError()
            if relationship_enabled(context) and output_limit < 1024:
                failure_reason = "request_budget_exceeded"
                raise ValueError()
            user = {"contextPack": context, "currentWorkingIntent": working, "contributionManifest": manifest,
                    "outputContract": _output_contract(context, manifest, self.config.response_contract)}
            body = self._request_body(user, output_limit)
            request_hash = _hash(body)
            if len(body) > self.config.max_request_bytes or time.monotonic() >= end:
                failure_reason = "request_budget_exceeded" if len(body) > self.config.max_request_bytes else "deadline_elapsed"
                raise ValueError()
        except Exception:
            self._transport(request, {"state": "not_sent", "reason": failure_reason, "providerRequestHash": request_hash})
            raise HTTPProviderFailure("not_sent") from None
        return self._execute_prepared(request, body, context, manifest, end)

    def _request_body(self, user, output_limit):
        return json.dumps({"model": self.config.model, "messages": [
            {"role": "system", "content": _system_prompt(user)}, {"role": "user", "content": json.dumps(user, ensure_ascii=False, allow_nan=False, separators=(",", ":"))}],
            "max_completion_tokens": output_limit, "stream": False,
            "n": 1, "response_format": {"type": "json_object"}}, ensure_ascii=False, allow_nan=False, separators=(",", ":")).encode("utf-8")

    def _response_value(self, raw):
        return _json(raw)

    _finish_reasons = ("stop", "length", "tool_calls", "function_call", "content_filter")

    def _execute_prepared(self, request, body, context, manifest, end):
        """Shared bounded HTTP mechanics, after the purpose-specific admission."""
        request_hash = _hash(body)
        if not self._slots.acquire(blocking=False):
            self._transport(request, {"state": "not_sent", "reason": "local_capacity_unavailable", "providerRequestHash": request_hash})
            raise HTTPProviderFailure("not_sent")
        done, cancelled, result = Event(), Event(), []
        self._observe(request.provider_call_id, "unknown")
        self._transport(request, _unknown_transport(request_hash))

        def invoke():
            try:
                result.append((True, self._call(request, body, context, manifest, end, cancelled)))
            except BaseException as error:
                result.append((False, error))
            finally:
                self._slots.release(); done.set()
        try:
            Thread(target=invoke, name="dreamecho-http-text", daemon=True).start()
        except Exception:
            self._slots.release(); self._observe(request.provider_call_id, "not_sent")
            self._transport(request, {"state": "not_sent", "reason": "local_capacity_unavailable", "providerRequestHash": request_hash})
            raise HTTPProviderFailure("not_sent") from None
        if not done.wait(max(0, end - time.monotonic())):
            cancelled.set(); self._observe(request.provider_call_id, "unknown")
            value = self.transport_observation(request.provider_call_id, request.runtime_request_hash)
            if value is not None and value["state"] == "unknown":
                value["reason"] = "deadline_elapsed"; self._transport(request, value)
            raise HTTPProviderUnknown()
        success, value = result[0]
        if success:
            return value
        if isinstance(value, HTTPProviderFailure):
            raise value from None
        raise HTTPProviderUnknown() from None

    def _call(self, request, body, context, manifest, end, cancelled):
        connection, response = None, None
        raw, reason, request_hash = bytearray(), "transport_error", _hash(body)
        sent = False
        def remaining():
            value = end - time.monotonic()
            if cancelled.is_set() or value <= 0:
                raise TimeoutError()
            return value
        try:
            secret = self._resolve(self.config.credential_reference)
            remaining()
            if not _text(secret, 8192):
                raise ValueError()
            cls = http.client.HTTPSConnection if self._url.scheme == "https" else http.client.HTTPConnection
            kwargs = {"timeout": remaining()}
            if cls is http.client.HTTPSConnection:
                kwargs["context"] = ssl.create_default_context()
            connection = cls(self._url.hostname, self._url.port, **kwargs)
            connection.connect(); remaining()
            # Mark uncertain before the first socket write. Never infer zero from a connection error after here.
            sent = True
            connection.sock.settimeout(remaining())
            connection.request("POST", self._url.path or "/", body=body, headers={
                "Content-Type": "application/json", "Accept": "application/json", "Authorization": "Bearer " + secret,
                "Idempotency-Key": request.provider_idempotency_key, "X-DreamEcho-Provider-Call-Id": request.provider_call_id})
            connection.sock.settimeout(remaining())
            response = connection.getresponse()
            pairs = response.getheaders()
            if len(pairs) > 64 or sum(len(k) + len(v) for k, v in pairs) > 16384:
                raise ValueError()
            for name in ("Content-Type", "Content-Length", "Content-Encoding", "Transfer-Encoding"):
                if len([1 for key, _ in pairs if key.lower() == name.lower()]) > 1:
                    raise ValueError()
            if response.getheader("Content-Length") is not None and response.getheader("Transfer-Encoding") is not None:
                raise ValueError()
            headers = dict(pairs)
            if response.getheader("Content-Encoding", "identity").lower() != "identity":
                reason = "invalid_response"
                raise ValueError()
            if response.getheader("Content-Type", "").split(";")[0].strip().lower() != "application/json":
                reason = "invalid_response"
                raise ValueError()
            length = response.getheader("Content-Length")
            if length is not None and (not length.isascii() or not length.isdigit() or int(length) > self.config.max_response_bytes):
                reason = "response_budget_exceeded" if length.isascii() and length.isdigit() else "invalid_response"
                raise ValueError()
            while True:
                if connection.sock is not None:
                    connection.sock.settimeout(remaining())
                else:
                    remaining()
                block = response.read1(min(4096, self.config.max_response_bytes + 1 - len(raw)))
                if not block:
                    break
                raw.extend(block)
                self._transport(request, _unknown_transport(request_hash, observed=raw))
                if len(raw) > self.config.max_response_bytes:
                    reason = "response_budget_exceeded"
                    raise ValueError()
            remaining()
            if length is not None and len(raw) != int(length):
                reason = "invalid_response"
                raise ValueError()
            if response.status != 200:
                if self._verified_rejection is not None and self._verified_rejection(
                        response.status, headers, bytes(raw), request.provider_call_id, request.provider_idempotency_key) is True:
                    self._observe(request.provider_call_id, "response_received")
                    self._transport(request, {"state": "response_received", "outputState": "none", "providerRequestHash": request_hash,
                        "providerResponseHash": _hash(raw), "httpStatus": response.status, "billingItemId": None, "usage": {"kind": "absent"}})
                    raise HTTPProviderFailure("rejected_not_executed")
                reason = "unverified_rejection"
                raise ValueError()
            reason = "invalid_response"
            def receipt(billing_id, usage):
                self._transport(request, {"state": "response_received", "outputState": "none", "providerRequestHash": request_hash,
                    "providerResponseHash": _hash(raw), "httpStatus": response.status, "billingItemId": billing_id, "usage": usage})
            items, usage = self._response(bytes(raw), context, manifest, receipt)
            remaining()
            self._observe(request.provider_call_id, "response_received", usage)
            value = self.transport_observation(request.provider_call_id, request.runtime_request_hash)
            value["outputState"] = "complete"; self._transport(request, value)
            return items
        except HTTPProviderFailure:
            raise
        except BaseException:
            if not sent and not cancelled.is_set() and time.monotonic() < end:
                self._observe(request.provider_call_id, "not_sent")
                self._transport(request, {"state": "not_sent", "reason": "configuration_unavailable", "providerRequestHash": request_hash})
                raise HTTPProviderFailure("not_sent") from None
            value = self.transport_observation(request.provider_call_id, request.runtime_request_hash)
            if value is None or value["state"] != "response_received":
                if cancelled.is_set() or time.monotonic() >= end:reason = "deadline_elapsed"
                self._transport(request, _unknown_transport(request_hash, observed=raw, reason=reason))
            raise HTTPProviderUnknown() from None
        finally:
            if response is not None:
                response.close()
            if connection is not None:
                connection.close()

    def _response(self, raw, context, manifest, receipt):
        value = self._response_value(raw)
        keys = {"id", "object", "created", "model", "choices"}
        if not _known(value, keys, {"usage", "service_tier", "system_fingerprint"}):
            raise ValueError()
        if (not _text(value["id"], 128) or value["object"] != "chat.completion"
                or not _integer(value["created"], 0, _MAX_SAFE) or value["model"] != self.config.model
                or type(value["choices"]) is not list or len(value["choices"]) != 1):
            raise ValueError()
        if "service_tier" in value and value["service_tier"] not in (None, "auto", "default", "flex", "scale", "priority", "fast"):
            raise ValueError()
        if "system_fingerprint" in value and value["system_fingerprint"] is not None and not _text(value["system_fingerprint"], 256):
            raise ValueError()
        usage = value.get("usage")
        if "usage" in value and usage is None:raise ValueError()
        normalized_usage = _usage(usage)
        choice = value["choices"][0]
        if (not _known(choice, {"index", "message", "finish_reason"}, {"logprobs"}) or type(choice["index"]) is not int
                or choice["index"] != 0 or choice.get("logprobs") is not None
                or choice["finish_reason"] not in self._finish_reasons
                or not _known(choice["message"], {"role", "content"}, {"refusal", "annotations", "tool_calls", "function_call", "audio"})
                or choice["message"]["role"] != "assistant"):
            raise ValueError()
        # Known outer usage can describe a consumed call even when no usable candidate exists.
        receipt(value["id"], normalized_usage)
        message = choice["message"]
        if (choice["finish_reason"] != "stop" or any(message.get(k) is not None for k in ("refusal", "tool_calls", "function_call", "audio"))
                or ("annotations" in message and message["annotations"] != []) or not isinstance(message["content"], str)):
            raise ValueError()
        candidate = _json(choice["message"]["content"].encode("utf-8"))
        return self._payload(candidate, context, manifest), usage

    def _payload(self, candidate, context, manifest):
        if self.config.response_contract == "content_only_v2":
            if relationship_enabled(context):
                raise ValueError("content_only_v2_relationship_unsupported")
            items, private = model_content_v2.bind_content(candidate, context, manifest)
            validate_relationship_output(context, items)
            validate_items(self._validator, items, context, manifest)
            if "personaLearning" in context:
                return PersonaProviderResult(items, build_private_result(self._validator, context, private))
            return items
        expected = {"items", "privatePersonaCandidates"} if "personaLearning" in context else {"items"}
        if not _closed(candidate, expected) or type(candidate["items"]) is not list or not 1 <= len(candidate["items"]) <= 32:
            raise ValueError()
        validate_relationship_output(context, candidate["items"])
        validate_items(self._validator, candidate["items"], context, manifest)
        if "personaLearning" in context:
            return PersonaProviderResult(candidate["items"], build_private_result(self._validator, context, candidate["privatePersonaCandidates"]))
        return candidate["items"]





