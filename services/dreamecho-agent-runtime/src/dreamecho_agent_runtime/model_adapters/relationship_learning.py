"""Validate the Core-bound, public-only relationship learning directive."""
from dreamecho_agent_runtime.context import BoundaryViolation

POLICY_VERSION = "dreamecho.relationship_learning.public_evidence.v1"


def enabled(context):
    directive = context.get("relationshipLearning")
    if directive is None:
        if "relationshipLearning" in context:
            raise BoundaryViolation("relationship_learning_invalid")
        return False
    read = context.get("readScope", {})
    audience = context.get("outputAudience", {})
    expected = {"schemaVersion": "1", "policyVersion": POLICY_VERSION,
                "observerCharacterId": read.get("observerCharacterId"),
                "governanceRevision": context.get("governanceRevision"),
                "allowedLayers": ["l5_relationship"], "maxCandidates": 1}
    if (type(directive) is not dict or directive != expected or type(directive.get("maxCandidates")) is not int
            or context.get("role") != "actor" or context.get("projectionKind") != "public"
            or read.get("kind") != "character" or read.get("purpose") != "character_response"
            or not read.get("observerCharacterId") or read.get("governanceRevision") != context.get("governanceRevision")
            or audience.get("kind") != "public_scene"
            or audience.get("scope") != read.get("scope")
            or read.get("observerCharacterId") not in audience.get("participantCharacterIds", [])):
        raise BoundaryViolation("relationship_learning_invalid")
    return True


def validate_output(context, items):
    active = enabled(context)
    dialogue_count = 0
    candidates = 0
    groups = context.get("publicEvidenceGroups", [])
    group_map = {g["groupId"]: g for g in groups}
    if len(group_map) != len(groups):
        raise BoundaryViolation("relationship_learning_groups_invalid")
    for item in items:
        kind = item.get("kind")
        if kind == "dialogue":
            dialogue_count += 1
        elif kind == "memory_candidate" and active:
            candidates += 1
            ids = item.get("evidenceGroupIds")
            if (candidates > 1 or item.get("layer") != "l5_relationship"
                    or item.get("observerCharacterId") != context["readScope"]["observerCharacterId"]
                    or type(ids) is not list or not ids or len(ids) != len(set(ids))
                    or any(group_id not in group_map for group_id in ids)):
                raise BoundaryViolation("relationship_learning_candidate_invalid")
            sources = {}
            for group_id in ids:
                group = group_map[group_id]
                # Every qualifier is retained by the group, and all of its sources
                # must be present in its own manifest and the candidate union.
                components = group.get("components", {})
                component_refs = []
                for value in components.values():
                    values = value if isinstance(value, list) else [value]
                    for component in values:
                        if isinstance(component, dict) and "source" in component:
                            component_refs.append(component["source"])
                refs = group["sourceManifest"]["sources"]
                group_sources = {ref["sourceId"]: ref for ref in refs}
                if (len(group_sources) != len(refs) or any(group_sources.get(ref["sourceId"]) != ref for ref in component_refs)
                        or set(group_sources) != {ref["sourceId"] for ref in component_refs}):
                    raise BoundaryViolation("relationship_learning_group_closure")
                for ref in refs:
                    previous = sources.get(ref["sourceId"])
                    if previous is not None and previous != ref:
                        raise BoundaryViolation("relationship_learning_source_conflict")
                    sources[ref["sourceId"]] = ref
            manifest = item.get("sourceManifest", {})
            refs = manifest.get("sources", [])
            actual = {ref["sourceId"]: ref for ref in refs}
            if (len(actual) != len(refs) or actual != sources
                    or manifest.get("governanceRevision") != context.get("governanceRevision")):
                raise BoundaryViolation("relationship_learning_source_closure")
        else:
            raise BoundaryViolation("relationship_learning_kind_denied")
    if dialogue_count < 1:
        raise BoundaryViolation("relationship_learning_dialogue_required")
