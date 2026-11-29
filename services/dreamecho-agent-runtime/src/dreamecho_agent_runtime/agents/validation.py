"""Semantic admission of model output, before a candidate can leave Runtime."""
from typing import Any

from dreamecho_agent_runtime.context.schema import BoundaryViolation, CanonicalValidator
from dreamecho_agent_runtime.memory_candidates.validation import validate_memory_candidate


def validate_items(validator: CanonicalValidator, items: list[dict[str, Any]], context: dict[str, Any],
                   contribution_manifest: dict[str, Any] | None = None) -> None:
    observer = context["readScope"]["observerCharacterId"]
    contribution_manifest = contribution_manifest if contribution_manifest is not None else context["sourceManifest"]
    root_sources = {s["sourceId"]: s for s in contribution_manifest["sources"]}
    groups = {g["groupId"] for g in context.get("evidenceGroups", context.get("publicEvidenceGroups", []))}
    action_permissions = {"acknowledge_choice": "choose", "request_scene_transition": "explore",
                          "request_item_use": "use_item", "record_observation": "explore"}
    for item in items:
        validator.validate("ProposalItem", item)
        kind = item["kind"]
        if "speakerCharacterId" in item and item["speakerCharacterId"] != observer:
            raise BoundaryViolation("proposal_speaker_denied")
        if "audience" in item and item["audience"] != context["outputAudience"]:
            raise BoundaryViolation("proposal_audience_denied")
        if "sourceManifest" in item:
            manifest = item["sourceManifest"]
            sources = manifest["sources"]
            if (len(sources) != len({s["sourceId"] for s in sources}) or
                    any(root_sources.get(s["sourceId"]) != s for s in sources) or
                    manifest["governanceRevision"] != context["governanceRevision"]):
                raise BoundaryViolation("proposal_source_denied")
            # Text generation can depend on every input source. Preserve that exact closure.
            if kind == "dialogue" and manifest != contribution_manifest:
                raise BoundaryViolation("dialogue_source_closure")
        if kind == "memory_candidate":
            validate_memory_candidate(item, context)
        elif kind == "world_action":
            world = context["worldPerception"]
            if (item["expectedWorldRevision"] != world["worldRevision"] or
                    action_permissions[item["action"]] not in world["allowedActions"] or
                    not set(item["basisObservationIds"]).issubset(world["observationRefs"])):
                raise BoundaryViolation("proposal_action_denied")
            if item["action"] == "request_item_use" and item["targetId"] not in world["visibleItemIds"]:
                raise BoundaryViolation("proposal_item_not_visible")
        elif kind == "profile_candidate":
            fact = item["fact"]
            if (context.get("projectionKind") != "private" or fact["scope"] != context["readScope"] or
                    fact["visibility"] != context["outputAudience"] or
                    fact["purpose"] != context["readScope"]["purpose"] or
                    fact["lifecycle"] != "active" or fact["subjectId"] != context["outputAudience"]["principalId"] or
                    ("observerCharacterId" in fact and fact["observerCharacterId"] != observer) or
                    not set(fact["supportingEvidence"] + fact["counterEvidence"]).issubset(groups) or
                    any(root_sources.get(s["sourceId"]) != s for s in fact["sourceRefs"])):
                raise BoundaryViolation("profile_candidate_denied")
