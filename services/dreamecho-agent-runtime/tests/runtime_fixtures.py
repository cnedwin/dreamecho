"""Synthetic authorized fixtures; these never establish model quality or Core auth."""
from copy import deepcopy
from datetime import datetime, timezone
import hashlib
import json
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]
NOW = datetime(2026, 10, 31, 0, 1, tzinfo=timezone.utc)
HASH = "sha256:" + "a" * 64
CHARACTER = "de_character_" + "0" * 26
OTHER_CHARACTER = "de_character_" + "1" * 26


def digest(value):
    return "sha256:" + hashlib.sha256(json.dumps(value, sort_keys=True, separators=(",", ":"),
                                                 ensure_ascii=False, allow_nan=False).encode()).hexdigest()


def seal(context, dispatch=None):
    body = deepcopy(context)
    del body["contextReceipt"]["contextHash"]
    context["contextReceipt"]["contextHash"] = digest(body)
    if dispatch is not None:
        omitted = {"requestHash", "status", "authorizedAt", "expiresAt", "sendBoundary"}
        dispatch["requestHash"] = digest({"contextPack": context,
                                          "dispatch": {k: v for k, v in dispatch.items() if k not in omitted}})


class ExplicitTestVerifier:
    def verify_grant(self, grant):
        return grant["proof"] == "test-only-proof-012345678901234567890123456789"

    def verify_dispatch(self, dispatch):
        return dispatch["sendBoundary"]["consumptionProofHash"] == HASH


def fixture(kind="public", suffix="0"):
    file = {"public": "PublicActorContextPack", "private": "PrivateActorContextPack",
            "director": "DirectorContextPack"}[kind]
    context = json.loads((ROOT / f"contracts/examples/accepted/{file}.json").read_text())
    context["contextId"] = "de_context_" + suffix * 26
    context["contextReceipt"]["contextId"] = context["contextId"]
    context["readScope"]["permissions"] = ["metadata.read", "generation.use"]
    if kind == "private":
        context["readScope"]["permissions"].append("private_body.read")
        context["profileSlice"]["readScope"] = deepcopy(context["readScope"])
        context["profileSlice"]["audience"] = deepcopy(context["outputAudience"])
    context["worldPerception"]["visibleCharacterIds"] = [CHARACTER]
    dispatch = json.loads((ROOT / "contracts/examples/accepted/SentDispatchAuthorization.json").read_text())
    dispatch["dispatchAuthorizationId"] = "de_dispatch_" + suffix * 26
    dispatch["providerCallId"] = "de_providercall_" + suffix * 26
    dispatch["stepId"] = "actor-" + suffix
    dispatch["providerIdentity"] = "deterministic-fixture:test-only"
    dispatch["providerIdempotencyKey"] = "test-only-" + suffix * 32
    dispatch["readScope"] = deepcopy(context["readScope"])
    dispatch["outputAudience"] = deepcopy(context["outputAudience"])
    dispatch["expiresAt"] = "2026-10-31T01:00:00Z"
    dispatch["budget"]["normalLimit"] = 2
    dispatch["budget"]["callOrdinal"] = 1
    grants = []
    for action in ("context.read", "proposal.submit"):
        grants.append({"capabilityId": "de_capability_" + ("0" if action == "context.read" else "1") * 26,
                       "audience": "dreamecho-agent-runtime", "runId": context["runId"],
                       "turnId": context["turnId"], "agentRole": context["role"], "action": action,
                       "issuedAt": "2026-10-31T00:00:00Z", "expiresAt": "2026-10-31T01:00:00Z",
                       "executionFence": 0, "authorityGeneration": 0, "sourceVersion": HASH,
                       "budgetVersion": HASH, "proof": "test-only-proof-012345678901234567890123456789"})
    seal(context, dispatch)
    return context, grants, dispatch


def add_evidence(context, dispatch):
    group = json.loads((ROOT / "contracts/examples/accepted/EvidenceGroup.json").read_text())
    scope = deepcopy(context["readScope"])
    if scope["kind"] == "character" and context["outputAudience"]["kind"] == "public_scene":
        del scope["observerCharacterId"]
        scope.update(kind="public_scene", observerCharacterIds=[CHARACTER])
    group["scope"] = scope
    source = group["components"]["claim"]["source"]
    components = group["components"]
    components["conditions"] = [{"source": deepcopy(source), "role": "condition",
                                   "text": "Only if the gate is open.", "eventSequence": 0}]
    group["sourceManifest"]["sources"] = [deepcopy(source)]
    key = "evidenceGroups" if context.get("projectionKind") == "private" else "publicEvidenceGroups"
    context[key] = [group]
    context["sourceManifest"]["sources"] = [deepcopy(source)]
    context["contextReceipt"]["sourceManifest"] = deepcopy(context["sourceManifest"])
    context["contextReceipt"]["selections"] = [{"groupId": group["groupId"], "disposition": "selected",
                                                  "reason": "required", "sourceRefs": [deepcopy(source)]}]
    dispatch["sourceManifest"] = deepcopy(context["sourceManifest"])
    seal(context, dispatch)
    return group
