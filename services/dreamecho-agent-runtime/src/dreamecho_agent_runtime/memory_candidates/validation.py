"""Memory candidates retain evidence closure and never become persistent records here."""
from typing import Any

from dreamecho_agent_runtime.context.schema import BoundaryViolation


def validate_memory_candidate(item: dict[str, Any], context: dict[str, Any]) -> None:
    groups = {g["groupId"]: g for g in context.get("evidenceGroups", context.get("publicEvidenceGroups", []))}
    selected = item["evidenceGroupIds"]
    if (item["observerCharacterId"] != context["readScope"]["observerCharacterId"] or
            len(selected) != len(set(selected)) or not set(selected).issubset(groups)):
        raise BoundaryViolation("memory_candidate_evidence_denied")
    sources = {}
    for group_id in selected:
        for source in groups[group_id]["sourceManifest"]["sources"]:
            sources[source["sourceId"]] = source
    actual = item["sourceManifest"]["sources"]
    if (len(actual) != len({s["sourceId"] for s in actual}) or
            {s["sourceId"]: s for s in actual} != sources or
            item["sourceManifest"]["governanceRevision"] != context["governanceRevision"]):
        raise BoundaryViolation("memory_candidate_source_closure")
