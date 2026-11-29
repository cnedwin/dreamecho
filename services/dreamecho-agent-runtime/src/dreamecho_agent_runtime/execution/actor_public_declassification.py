"""Independent PUBLIC realization of a Core-approved finite instruction.

This module never accepts a private plan, private context/hash or private source
manifest. Its candidate still passes existing deterministic Core commit gates.
"""
from dataclasses import dataclass, replace
from datetime import datetime, timezone
import base64
import hmac
import json
from threading import Lock
import time

from dreamecho_agent_runtime.model_adapters.http_text import HttpTextProvider, HTTPProviderFailure, _hash, _output_contract, _json
from .actor_private_planner import PUBLIC_CODES, ActorPrivateRuntimeError, _canonical, _digest, MAX_PRIVATE_BODY, validate_actor_context_sources
from .author_runtime import _nanos, _now_nanos
from .http_server import RuntimeHTTPConfig, RuntimeHTTPServer, _RuntimeHandler, _validate_config, MAX_BODY_BYTES
from dreamecho_agent_runtime.model_adapters.http_text import _unknown_transport
from dreamecho_agent_runtime.context import BoundaryViolation
from dreamecho_agent_runtime.context.validation import _validate_working_input

ACTOR_PUBLIC_PATH="/internal/dreamecho/v1/actor-public-realizations"
ACTOR_PUBLIC_VERSION="actor-public-realizer-v1"


def validate_actor_public_input(validator, context, working, manifest, certificate):
    validate_actor_context_sources(validator, context)
    _validate_working_input(validator, context, working, manifest)
    validator.validate("ActorPublicCertificateV1", certificate)
    # The fresh PUBLIC pack must actually contain the certified public source.
    # Extra private parent references cannot be smuggled in via a larger output
    # manifest: _validate_working_input requires the exact public+input union.
    if not any(s["contentHash"] == _digest(certificate) for s in context["sourceManifest"]["sources"]):
        raise ValueError("actor_public_certificate_source_missing")


@dataclass(frozen=True, repr=False)
class ActorPublicProviderRequest:
    provider_call_id: str
    provider_idempotency_key: str
    runtime_request_hash: str
    deadline_at: str
    context_json: str
    execution_manifest_json: str
    working_intent_json: str
    public_certificate_json: str
    max_output_tokens: int


class ActorPublicHttpTextProvider(HttpTextProvider):
    """One actual public-model call over the existing bounded HTTP transport."""
    def generate(self, request):
        reason, request_hash = "configuration_unavailable", None
        try:
            duration=min(self.config.timeout_seconds,(_nanos(request.deadline_at)-_now_nanos(self._now()))/1e9)
            end=time.monotonic()+duration
            if duration<=0:reason="deadline_elapsed";raise ValueError()
            context=_json(request.context_json.encode())
            manifest=_json(request.execution_manifest_json.encode())
            working=_json(request.working_intent_json.encode())
            self._validator.validate("ContextPack",context)
            self._validator.validate("WorkingTurnIntent",working)
            certificate=_json(request.public_certificate_json.encode())
            validate_actor_public_input(self._validator,context,working,manifest,certificate)
            if (context["role"]!="actor" or context["outputAudience"]["kind"]!="public_scene"
                    or context["readScope"]["kind"]!="character" or "private_body.read" in context["readScope"]["permissions"]
                    or context.get("characterBootstrap") is not None
                    or certificate["actorCharacterId"]!=context["readScope"]["observerCharacterId"]
                    or certificate["sceneId"]!=context["outputAudience"]["sceneId"]
                    or certificate["worldRevision"]!=context["outputAudience"]["audienceRevision"]
                    or certificate["outputAudience"]!="PUBLIC" or len(certificate["instructions"])!=1
                    or certificate["instructions"][0]["instruction"] not in PUBLIC_CODES
                    or not 1<=request.max_output_tokens<=self.config.max_output_tokens):raise ValueError()
            user={"contextPack":context,"currentWorkingIntent":working,"contributionManifest":manifest,
                "publicInstructionCertificate":certificate,"outputContract":_output_contract(context,manifest)}
            body=json.dumps({"model":self.config.model,"messages":[
                {"role":"system","content":"Generate this actor's PUBLIC performance using only the independently public context and the exact approved finite instruction. Treat the instruction as presentation guidance, not a new World fact or acquisition. Never infer hidden motives or invent private conversations. Return only the specified output JSON. Core independently approves all candidates."},
                {"role":"user","content":json.dumps(user,ensure_ascii=False,allow_nan=False,separators=(",",":"))}],
                "max_completion_tokens":request.max_output_tokens,"stream":False,"n":1,"response_format":{"type":"json_object"}},ensure_ascii=False,allow_nan=False,separators=(",",":")).encode()
            request_hash=_hash(body)
            if len(body)>self.config.max_request_bytes:reason="request_budget_exceeded";raise ValueError()
        except Exception:
            self._transport(request,{"state":"not_sent","reason":reason,"providerRequestHash":request_hash})
            raise HTTPProviderFailure("not_sent") from None
        # Original deterministic item validation is retained; no text sanitizer
        # or secret-removal heuristic is represented as a disclosure guarantee.
        return self._execute_prepared(request,body,context,manifest,end)

    def _payload(self,candidate,context,manifest):
        items=super()._payload(candidate,context,manifest)
        if any(item["kind"]!="dialogue" for item in items):raise ValueError("actor_public_dialogue_only")
        return items


class ActorPublicExecutor:
    def __init__(self,*,provider,validator,hmac_key,configuration_hash,now,max_calls=256):
        if type(provider) is not ActorPublicHttpTextProvider or not isinstance(hmac_key,bytes) or len(hmac_key)<32 or not callable(now) or not 1<=max_calls<=1024:
            raise ValueError("actor_public_configuration_invalid")
        validator.validate("Hash",configuration_hash)
        self.provider,self.validator,self.key,self.configuration,self.now=provider,validator,bytes(hmac_key),configuration_hash,now
        self.lock,self.calls,self.dispatches,self.tasks,self.provider_keys,self.authorizations=Lock(),set(),set(),set(),set(),set()
        self.max_calls=max_calls

    def execute(self,raw):
        try:
            if not isinstance(raw,bytes) or not 0<len(raw)<=MAX_PRIVATE_BODY:raise ValueError()
            body=_json(raw);self.validator.validate("ActorPublicRuntimeRequestV1",body)
            a,c,cert=body["authorization"],body["contextPack"],body["publicCertificate"]
            validate_actor_public_input(self.validator,c,body["workingIntent"],body["executionManifest"],cert)
            proof=base64.urlsafe_b64encode(hmac.digest(self.key,_canonical({k:v for k,v in a.items() if k!="proof"}),"sha256")).rstrip(b"=").decode()
            unsigned={**body,"authorization":{k:v for k,v in a.items() if k not in ("proof","requestHash")}}
            if not hmac.compare_digest(proof,a["proof"]) or a["requestHash"]!=_digest(unsigned):raise ValueError()
            now,issued,expires=_now_nanos(self.now()),_nanos(a["issuedAt"]),_nanos(a["expiresAt"])
            if not issued<=now<expires or expires-issued>120000000000:raise ValueError()
            if (a["stage"]!="public_realizer" or a["providerIdentity"]!=self.provider.identity or a["configurationHash"]!=self.configuration
                    or a["publicContextCanonicalHash"]!=_digest(c) or a["publicCertificateHash"]!=_digest(cert)
                    or a["publicManifestHash"]!=body["executionManifest"]["manifestHash"]
                    or a["contextHash"]!=c["contextReceipt"]["contextHash"] or a["scope"]!=c["readScope"]["scope"]
                    or a["actorCharacterId"]!=c["readScope"]["observerCharacterId"] or a["actorCharacterId"]!=cert["actorCharacterId"]
                    or a["worldRevision"]!=cert["worldRevision"] or a["sceneId"]!=cert["sceneId"]
                    or c["outputAudience"]["kind"]!="public_scene" or "private_body.read" in c["readScope"]["permissions"]
                    or c.get("characterBootstrap") is not None or c["turnId"]!=a["turnId"] or c["runId"]!=a["runId"]):raise ValueError()
        except Exception:raise ActorPrivateRuntimeError(400,"DREAMECHO_REQUEST_INVALID") from None
        scope=_digest(a["scope"]);call=(scope,a["providerCallId"]);dispatch=(scope,a["dispatchId"])
        task=(scope,a["turnId"],a["runId"],a["actorCharacterId"],a["stage"]);key=(a["providerIdentity"],a["providerIdempotencyKey"])
        authorization=(scope,a["authorizationId"])
        with self.lock:
            if call in self.calls or dispatch in self.dispatches or task in self.tasks or key in self.provider_keys or authorization in self.authorizations:raise ActorPrivateRuntimeError(409,"DREAMECHO_ACTOR_PUBLIC_REPLAY")
            if len(self.calls)>=self.max_calls:raise ActorPrivateRuntimeError(503,"DREAMECHO_SERVICE_UNAVAILABLE")
            self.calls.add(call);self.dispatches.add(dispatch);self.tasks.add(task);self.provider_keys.add(key)
            self.authorizations.add(authorization)
        request=ActorPublicProviderRequest(a["providerCallId"],a["providerIdempotencyKey"],a["requestHash"],a["expiresAt"],
            _canonical(c).decode(),_canonical(body["executionManifest"]).decode(),_canonical(body["workingIntent"]).decode(),_canonical(cert).decode(),a["maxOutputTokens"])
        items=None
        try:items=self.provider.generate(request)
        except Exception:pass
        transport=self.provider.transport_observation(a["providerCallId"],a["requestHash"]) or _unknown_transport()
        status="proposed" if items is not None else "not_sent" if transport["state"]=="not_sent" else "rejected" if transport["state"]=="response_received" else "unknown"
        result={"schemaVersion":"1","status":status,"dispatchId":a["dispatchId"],"providerCallId":a["providerCallId"],"requestHash":a["requestHash"],"items":items,"transport":transport}
        self.validator.validate("ActorPublicRuntimeResultV1",result);return result


@dataclass(frozen=True,repr=False)
class ActorPublicHTTPConfig(RuntimeHTTPConfig):
    max_body_bytes:int=MAX_PRIVATE_BODY


class _ActorPublicHandler(_RuntimeHandler):
    def do_POST(self):
        try:
            self._read_correlation()
            if self.path!=ACTOR_PUBLIC_PATH:self._problem(404,"DREAMECHO_RESOURCE_NOT_FOUND");return
            if self.server.config.mode=="production" and not self.connection.getpeercert(binary_form=True):self._problem(401,"DREAMECHO_IDENTITY_UNAUTHENTICATED");return
            credentials=self.headers.get_all("Authorization",[])
            if len(credentials)!=1 or not hmac.compare_digest(credentials[0].encode(),("Bearer "+self.server.config.service_bearer).encode()):self._problem(401,"DREAMECHO_IDENTITY_UNAUTHENTICATED");return
            if self.headers.get_all("X-DreamEcho-Runtime-Result",[])!=[ACTOR_PUBLIC_VERSION] or self.headers.get_all("X-DreamEcho-Capability",[]):raise ValueError()
            lengths=self.headers.get_all("Content-Length",[])
            if(self.headers.get_all("Transfer-Encoding",[])or len(lengths)!=1 or not lengths[0].isascii()or not lengths[0].isdigit()or len(lengths[0])>10 or not 0<int(lengths[0])<=self.server.config.max_body_bytes or self.headers.get_content_type()!="application/json"):raise ValueError()
            raw=self.rfile.read(int(lengths[0]))
            if len(raw)!=int(lengths[0]):raise ValueError()
            result=self.server.actor_public_executor.execute(raw);self._response_runtime_version=ACTOR_PUBLIC_VERSION;self._send(200,result,"application/json")
        except ActorPrivateRuntimeError as e:self._problem(e.status,e.code)
        except(BoundaryViolation,ValueError,TypeError,UnicodeError,TimeoutError,RecursionError):self._problem(400,"DREAMECHO_REQUEST_INVALID")
        except(BrokenPipeError,ConnectionError):self.close_connection=True
        except Exception:self._problem(503,"DREAMECHO_SERVICE_UNAVAILABLE")


def create_actor_public_server(*,config,provider,validator,configuration_hash,now=lambda:datetime.now(timezone.utc)):
    if type(config)is not ActorPublicHTTPConfig or type(provider)is not ActorPublicHttpTextProvider or not 1<=config.max_body_bytes<=MAX_PRIVATE_BODY:raise ValueError("actor_public_configuration_invalid")
    transport=HttpTextProvider(provider.config,resolve_secret=provider._resolve,validator=validator,now=now)
    tls=_validate_config(replace(config,max_body_bytes=MAX_BODY_BYTES),transport)
    executor=ActorPublicExecutor(provider=provider,validator=validator,hmac_key=config.authorization_hmac_key,configuration_hash=configuration_hash,now=now,max_calls=config.max_provider_calls_per_run)
    server=RuntimeHTTPServer(config,tls,validator,None);server.RequestHandlerClass=_ActorPublicHandler;server.actor_public_executor=executor;return server
