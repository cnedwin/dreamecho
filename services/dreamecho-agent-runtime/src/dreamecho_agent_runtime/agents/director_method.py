"""Source-bound declarative public Director methods; no supplier or state port.

The local method is deliberately distinct from purchased model execution. A
future model adapter produces the same structured proposal, but cannot run until
Core supplies an independent funded budget and durable one-use dispatch.
"""
from copy import deepcopy
from dataclasses import dataclass
from datetime import datetime, timezone
from typing import Any, Protocol, Literal

from dreamecho_agent_runtime.context import BoundaryViolation, CanonicalValidator, canonical_hash

PROTOCOL = "dreamecho.director_method.v1"


class DirectorProposalAdapter(Protocol):
    """Typed candidate adapter only; this interface grants no procurement."""

    def propose(self, public_input: dict[str, Any], configuration: dict[str, Any]) -> dict[str, Any]: ...


class ClosedModelDirectorAdapter:
    def propose(self, public_input: dict[str, Any], configuration: dict[str, Any]) -> dict[str, Any]:
        raise BoundaryViolation("director_model_dispatch_authorization_required")


@dataclass(frozen=True, repr=False)
class DirectorMethodResult:
    status: Literal["proposed", "closed", "rejected"]
    proposal: dict[str, Any] | None = None
    error_code: str | None = None
    provider_calls: Literal[0] = 0


def execute_public_director_method(validator: CanonicalValidator, public_input: dict[str, Any],
                                   configuration: dict[str, Any], *, now: datetime) -> DirectorMethodResult:
    """Construct candidates directly from a closed public input, never private context.

    Repeating a local read is harmless: this function has no transport, wallet,
    World, acquisition, persistence, credential, import-loader or nested agent port.
    """
    try:
        value, config = deepcopy(public_input), deepcopy(configuration)
        validator.validate("DirectorMethodPublicInputV1", value)
        validator.validate("DirectorConfigurationV1", config)
        if value["protocol"] != PROTOCOL or value["methodVersion"] != canonical_hash(config):
            raise BoundaryViolation("director_method_version_mismatch")
        method, budget = config["method"], value["budget"]
        if method["mode"] == "requires_model_dispatch":
            return DirectorMethodResult("closed", error_code="director_model_dispatch_authorization_required")
        if (budget["kind"] != "unfunded_pre_turn_read" or type(budget["providerCalls"]) is not int
                or budget["providerCalls"] != 0 or budget["depth"] != 1
                or budget["maxDepth"] != method["maxDepth"]
                or budget["maxSuggestions"] != method["maxSuggestions"]):
            raise BoundaryViolation("director_parent_budget_denied")
        deadline = datetime.fromisoformat(budget["deadlineAt"].replace("Z", "+00:00"))
        if now.tzinfo is None or deadline <= now.astimezone(timezone.utc):
            raise BoundaryViolation("director_deadline_elapsed")
        read, audience, scene = value["readScope"], value["outputAudience"], value["scene"]
        ids = [a["characterId"] for a in value["characters"]]
        if (read["kind"] != "public_scene" or audience["kind"] != "public_scene"
                or read["scope"] != audience["scope"] or read["sceneId"] != scene["sceneId"]
                or audience["sceneId"] != scene["sceneId"] or audience["audienceRevision"] != value["worldRevision"]
                or read["observerCharacterIds"] != ids or audience["participantCharacterIds"] != ids
                or ids != sorted(set(ids)) or read["purpose"] != "story_generation"
                or read["permissions"] != ["metadata.read", "generation.use"]
                or read["governanceRevision"] != value["governanceRevision"]
                or value["sourceManifest"]["governanceRevision"] != value["governanceRevision"]):
            raise BoundaryViolation("director_public_scope_denied")
        slots = value["availableIntents"]
        slot_ids = [s["slotId"] for s in slots]
        if slot_ids != sorted(set(slot_ids)):
            raise BoundaryViolation("director_slot_identity_denied")
        for slot in slots:
            intent = slot["intent"]
            allowed = {"choice": "choose", "item": "use_item", "exploration": "explore"}
            if (intent["type"] != allowed[slot["kind"]] or
                    slot["slotId"] != canonical_hash({"kind": slot["kind"], "intent": intent})):
                raise BoundaryViolation("director_existing_intent_denied")
        for prompt in value["configuredPrompts"]:
            if prompt not in config["prompts"] or prompt["sceneId"] != scene["sceneId"]:
                raise BoundaryViolation("director_prompt_catalog_denied")
        candidates: list[dict[str, Any]] = []

        def stage() -> None:
            candidates.append({"kind": "public_stage", "characterId": ids[value["worldRevision"] % len(ids)],
                               "expression": method["expression"], "gesture": method["gesture"],
                               "intensity": method["intensity"]})

        if method["focus"] == "dialogue":
            stage()
        for slot in slots:
            if ((method["focus"] == "decision" and slot["kind"] != "choice") or
                    (method["focus"] == "exploration" and slot["kind"] == "choice")):
                continue
            candidates.append({"kind": "existing_intent", "slotId": slot["slotId"]})
        candidates.extend({"kind": "configured_prompt", "promptId": p["promptId"]}
                          for p in value["configuredPrompts"])
        if method["focus"] != "dialogue":
            stage()
        proposal = {"schemaVersion": "1", "protocol": PROTOCOL, "methodVersion": value["methodVersion"],
                    "publicInputHash": canonical_hash(value), "expectedWorldRevision": value["worldRevision"],
                    "sourceManifest": deepcopy(value["sourceManifest"]), "outputAudience": deepcopy(audience),
                    "candidates": candidates[:method["maxSuggestions"]]}
        validator.validate("DirectorProposalV1", proposal)
        return DirectorMethodResult("proposed", proposal)
    except BoundaryViolation as error:
        return DirectorMethodResult("rejected", error_code=str(error))
    except Exception:
        return DirectorMethodResult("rejected", error_code="director_method_boundary_error")
