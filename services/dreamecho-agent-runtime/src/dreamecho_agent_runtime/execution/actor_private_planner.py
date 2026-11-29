"""One-use actor-private finite planner; never a public dialogue producer.

Core signs real task/fence/context/route evidence. No signer lives here. Provider
observations feed the existing call ledger; a candidate never changes World.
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

import rfc8785

from dreamecho_agent_runtime.context import BoundaryViolation
from dreamecho_agent_runtime.context.validation import (context_hash, _validate_sources,
    _validate_memory_record_versions, _validate_character_bootstrap, _validate_relationships,
    _validate_working_input)
from dreamecho_agent_runtime.model_adapters.http_text import HttpTextProvider, HTTPProviderFailure, _json, _hash, _unknown_transport
from .http_server import RuntimeHTTPConfig, RuntimeHTTPServer, _RuntimeHandler, _validate_config, MAX_BODY_BYTES
from .author_runtime import _nanos, _now_nanos

ACTOR_PRIVATE_PATH = "/internal/dreamecho/v1/actor-private-plans"
ACTOR_PRIVATE_VERSION = "actor-private-plan-v1"
MAX_PRIVATE_BODY = 1179648
PUBLIC_CODES = frozenset(("ACKNOWLEDGE", "ASK_PUBLIC_QUESTION", "DECLINE_POLITELY", "EXPRESS_CAUTION", "OFFER_PUBLIC_HELP"))


def _canonical(value):
    return rfc8785.dumps(value)


def _digest(value):
    return _hash(_canonical(value))


def validate_actor_context_sources(validator, context):
    """Reuse Core-projection structural checks without forging legacy permits."""
    validator.validate("ContextPack", context)
    if context["contextReceipt"]["contextHash"] != context_hash(context):
        raise ValueError("actor_context_receipt_mismatch")
    _validate_memory_record_versions(validator, context)
    _validate_sources(context)
    _validate_character_bootstrap(context)
    _validate_relationships(context)


def validate_selection(value, options):
    """No text stripping, repair, coercion, guessed code or partial acceptance."""
    if (type(value) is not dict or set(value) != {"schemaVersion", "optionIds"}
            or value["schemaVersion"] != "1" or type(value["optionIds"]) is not list
            or len(value["optionIds"]) != 1 or type(value["optionIds"][0]) is not str):
        raise ValueError("actor_private_output_rejected")
    allowed = {o["optionId"] for o in options}
    if len(allowed) != len(options) or len({o["publicInstruction"] for o in options})!=len(options) or any(o["targetId"]!="" for o in options) or value["optionIds"][0] not in allowed:
        raise ValueError("actor_private_output_rejected")
    return deepcopy(value)


@dataclass(frozen=True, repr=False)
class ActorPrivateProviderRequest:
    provider_call_id: str
    provider_idempotency_key: str
    runtime_request_hash: str
    deadline_at: str
    context: dict
    working_intent: dict
    options: list
    max_output_tokens: int


class ActorPrivateHttpTextProvider(HttpTextProvider):
    def generate(self, request):
        reason, body_hash = "configuration_unavailable", None
        try:
            duration = min(self.config.timeout_seconds, (_nanos(request.deadline_at)-_now_nanos(self._now()))/1e9)
            end = time.monotonic()+duration
            if duration <= 0:reason = "deadline_elapsed";raise ValueError()
            if not 1 <= request.max_output_tokens <= self.config.max_output_tokens:raise ValueError()
            options = deepcopy(request.options)
            shape = {"type": "object", "additionalProperties": False, "required": ["schemaVersion", "optionIds"],
                "properties": {"schemaVersion": {"const": "1"}, "optionIds": {"type": "array", "minItems": 1,
                    "maxItems": 1, "items": {"type": "string", "enum": [o["optionId"] for o in options]}}}}
            body = json.dumps({"model": self.config.model, "messages": [
                {"role": "system", "content": "Select exactly one provided option for this actor. Return only the specified JSON schema. Do not return reasons, thoughts, dialogue, tools or private facts. You cannot authorize disclosure or modify World, relationships, profiles or money."},
                {"role": "user", "content": json.dumps({"privateContextPack": request.context,
                    "currentWorkingIntent": request.working_intent,
                    "allowedOptions": options, "outputSchema": shape}, ensure_ascii=False, allow_nan=False)}],
                "max_completion_tokens": request.max_output_tokens, "stream": False, "n": 1,
                "response_format": {"type": "json_object"}}, ensure_ascii=False, allow_nan=False, separators=(",", ":")).encode()
            body_hash = _hash(body)
            if len(body)>self.config.max_request_bytes:reason = "request_budget_exceeded";raise ValueError()
        except Exception:
            self._transport(request, {"state": "not_sent", "reason": reason, "providerRequestHash": body_hash})
            raise HTTPProviderFailure("not_sent") from None
        return self._execute_prepared(request, body, options, None, end)

    def _payload(self, payload, options, _manifest):
        self._validator.validate("ActorPrivateSelectionV1", payload)
        return validate_selection(payload, options)


class ActorPrivateRuntimeError(Exception):
    def __init__(self, status, code):
        self.status, self.code = status, code
        super().__init__(code)


class ActorPrivateExecutor:
    def __init__(self, *, provider, validator, hmac_key, configuration_hash, now, max_calls=256):
        if type(provider) is not ActorPrivateHttpTextProvider or not isinstance(hmac_key, bytes) or len(hmac_key)<32 or not callable(now) or not 1<=max_calls<=1024:
            raise ValueError("actor_private_configuration_invalid")
        validator.validate("Hash", configuration_hash)
        self.provider, self.validator, self.key, self.configuration, self.now = provider, validator, bytes(hmac_key), configuration_hash, now
        self.lock, self.calls, self.dispatches, self.tasks, self.provider_keys, self.authorizations = Lock(), set(), set(), set(), set(), set()
        self.max_calls = max_calls

    def admit(self, body):
        self.validator.validate("ActorPrivateRuntimeRequestV1", body)
        auth, context, options = body["authorization"], body["contextPack"], body["options"]
        validate_actor_context_sources(self.validator, context)
        _validate_working_input(self.validator, context, body["workingIntent"], context["sourceManifest"])
        proof = base64.urlsafe_b64encode(hmac.digest(self.key, _canonical({k:v for k,v in auth.items() if k!="proof"}), "sha256")).rstrip(b"=").decode()
        unsigned = {**body, "authorization": {k:v for k,v in auth.items() if k not in ("requestHash", "proof")}}
        if not hmac.compare_digest(proof, auth["proof"]) or auth["requestHash"]!=_digest(unsigned):
            raise ActorPrivateRuntimeError(403,"DREAMECHO_IDENTITY_FORBIDDEN")
        current, issued, expires = _now_nanos(self.now()), _nanos(auth["issuedAt"]), _nanos(auth["expiresAt"])
        if not issued<=current<expires or expires-issued>120000000000:raise ValueError()
        read, output = context["readScope"], context["outputAudience"]
        # The actor identity is real and exact, not AUTHOR/media or invented
        # World IDs. Output stays observer-private at this stage.
        if (auth["stage"]!="private_planner" or auth["configurationHash"]!=self.configuration
                or auth["providerIdentity"]!=self.provider.identity or auth["contextHash"]!=context["contextReceipt"]["contextHash"]
                or auth["contextCanonicalHash"]!=_digest(context) or auth["optionsHash"]!=_digest(options)
                or context["role"]!="actor" or context["turnId"]!=auth["turnId"] or context["runId"]!=auth["runId"]
                or context["sourceManifest"]["manifestHash"]!=auth["manifestHash"]
                or read["kind"]!="character" or read["observerCharacterId"]!=auth["actorCharacterId"]
                or read["purpose"]!="character_response" or "private_body.read" not in read["permissions"]
                or output["kind"]!="private_character" or output["observerCharacterId"]!=auth["actorCharacterId"]
                or auth["sceneId"]!=read["sceneId"] or auth["worldRevision"]!=output["audienceRevision"]
                or auth["scope"]!=read["scope"] or auth["scope"]!=output["scope"]
                or auth["maxOutputTokens"]>self.provider.config.max_output_tokens
                or len({o["optionId"] for o in options})!=len(options)
                or len({o["publicInstruction"] for o in options})!=len(options)
                or any(o["targetId"]!="" or o["publicInstruction"] not in PUBLIC_CODES for o in options)):
            raise ValueError()
        return auth, context, options

    def execute(self, raw):
        try:
            if not isinstance(raw,bytes) or not 0<len(raw)<=MAX_PRIVATE_BODY:raise ValueError()
            body=_json(raw);auth,context,options=self.admit(body)
        except ActorPrivateRuntimeError:raise
        except Exception:raise ActorPrivateRuntimeError(400,"DREAMECHO_REQUEST_INVALID") from None
        scope=_digest(auth["scope"])
        call=(scope,auth["providerCallId"]);dispatch=(scope,auth["dispatchId"])
        task=(scope,auth["turnId"],auth["runId"],auth["actorCharacterId"],auth["stage"])
        provider_key=(auth["providerIdentity"],auth["providerIdempotencyKey"])
        authorization=(scope,auth["authorizationId"])
        with self.lock:
            if call in self.calls or dispatch in self.dispatches or task in self.tasks or provider_key in self.provider_keys or authorization in self.authorizations:
                raise ActorPrivateRuntimeError(409,"DREAMECHO_ACTOR_PRIVATE_REPLAY")
            if len(self.calls)>=self.max_calls:raise ActorPrivateRuntimeError(503,"DREAMECHO_SERVICE_UNAVAILABLE")
            self.calls.add(call);self.dispatches.add(dispatch);self.tasks.add(task);self.provider_keys.add(provider_key)
            self.authorizations.add(authorization)
        request=ActorPrivateProviderRequest(auth["providerCallId"],auth["providerIdempotencyKey"],auth["requestHash"],auth["expiresAt"],context,body["workingIntent"],options,auth["maxOutputTokens"])
        selection=None
        try:selection=self.provider.generate(request)
        except Exception:pass
        transport=self.provider.transport_observation(auth["providerCallId"],auth["requestHash"])
        if transport is None:transport=_unknown_transport()
        status="proposed" if selection is not None else "not_sent" if transport["state"]=="not_sent" else "rejected" if transport["state"]=="response_received" else "unknown"
        result={"schemaVersion":"1","status":status,"dispatchId":auth["dispatchId"],"providerCallId":auth["providerCallId"],
            "requestHash":auth["requestHash"],"selection":selection,"transport":transport}
        self.validator.validate("ActorPrivateRuntimeResultV1",result)
        return result


@dataclass(frozen=True, repr=False)
class ActorPrivateHTTPConfig(RuntimeHTTPConfig):
    max_body_bytes: int = MAX_PRIVATE_BODY


class _ActorPrivateHandler(_RuntimeHandler):
    def do_POST(self):
        try:
            self._read_correlation()
            if self.path!=ACTOR_PRIVATE_PATH:self._problem(404,"DREAMECHO_RESOURCE_NOT_FOUND");return
            if self.server.config.mode=="production" and not self.connection.getpeercert(binary_form=True):
                self._problem(401,"DREAMECHO_IDENTITY_UNAUTHENTICATED");return
            credentials=self.headers.get_all("Authorization",[])
            if len(credentials)!=1 or not hmac.compare_digest(credentials[0].encode(),("Bearer "+self.server.config.service_bearer).encode()):
                self._problem(401,"DREAMECHO_IDENTITY_UNAUTHENTICATED");return
            if self.headers.get_all("X-DreamEcho-Runtime-Result",[])!=[ACTOR_PRIVATE_VERSION]:raise ValueError()
            if self.headers.get_all("X-DreamEcho-Capability",[]):raise ValueError()
            lengths=self.headers.get_all("Content-Length",[])
            if (self.headers.get_all("Transfer-Encoding",[]) or len(lengths)!=1 or not lengths[0].isascii() or not lengths[0].isdigit()
                    or len(lengths[0])>10 or not 0<int(lengths[0])<=self.server.config.max_body_bytes
                    or self.headers.get_content_type()!="application/json"):raise ValueError()
            raw=self.rfile.read(int(lengths[0]))
            if len(raw)!=int(lengths[0]):raise ValueError()
            result=self.server.actor_private_executor.execute(raw)
            self._response_runtime_version=ACTOR_PRIVATE_VERSION
            self._send(200,result,"application/json")
        except ActorPrivateRuntimeError as error:self._problem(error.status,error.code)
        except (BoundaryViolation,ValueError,TypeError,UnicodeError,TimeoutError,RecursionError):self._problem(400,"DREAMECHO_REQUEST_INVALID")
        except (BrokenPipeError,ConnectionError):self.close_connection=True
        except Exception:self._problem(503,"DREAMECHO_SERVICE_UNAVAILABLE")


def create_actor_private_server(*,config,provider,validator,configuration_hash,now=lambda:datetime.now(timezone.utc)):
    if type(config) is not ActorPrivateHTTPConfig or type(provider) is not ActorPrivateHttpTextProvider or not 1<=config.max_body_bytes<=MAX_PRIVATE_BODY:
        raise ValueError("actor_private_configuration_invalid")
    transport=HttpTextProvider(provider.config,resolve_secret=provider._resolve,validator=validator,now=now)
    tls=_validate_config(replace(config,max_body_bytes=MAX_BODY_BYTES),transport)
    executor=ActorPrivateExecutor(provider=provider,validator=validator,hmac_key=config.authorization_hmac_key,
        configuration_hash=configuration_hash,now=now,max_calls=config.max_provider_calls_per_run)
    server=RuntimeHTTPServer(config,tls,validator,None)
    server.RequestHandlerClass=_ActorPrivateHandler;server.actor_private_executor=executor
    return server
