"""Strict semantics for Core-attested historical lineage; never a data reader.

validate_context calls these checks only after dispatch/grant HMAC verification
and exact context/request hashes. A parent certificate is a Core attestation in
that signed envelope, not a Runtime-created proof or new acquisition authority.
"""
from dataclasses import dataclass
from datetime import datetime
from typing import Any, Mapping

from .schema import BoundaryViolation
from .publication_ugc_context import validate_approved_experiment_context


@dataclass(frozen=True)
class BranchForkPaths:
    source_metadata: frozenset[tuple] = frozenset()
    scope_metadata: frozenset[tuple] = frozenset()
    run_metadata: frozenset[tuple] = frozenset()
    scene_metadata: frozenset[tuple] = frozenset()


def _require(value: bool, code: str) -> None:
    if not value:
        raise BoundaryViolation(code)


def _time(value: str) -> datetime:
    return datetime.fromisoformat(value.replace("Z", "+00:00"))


def _path(edges: list[dict[str, Any]], identity: Mapping[str, Any],
          origin: Mapping[str, Any], revision: int, cutoff_at: datetime) -> None:
    _require(1 <= len(edges) <= 16 and
             origin["tenantId"] == identity["tenantId"] and
             origin["instanceId"] == identity["instanceId"], "fork_origin_owner_scope")
    branch = origin["branchId"]
    visited = {branch}
    sequence = -1
    stamp = None
    for edge in edges:
        instant = _time(edge["snapshotCapturedAt"])
        _require(edge["fromBranchId"] == branch and
                 edge["toBranchId"] not in visited and
                 type(edge["forkAtEventSequence"]) is int and
                 sequence <= edge["forkAtEventSequence"] <= revision and
                 instant <= cutoff_at and (stamp is None or stamp <= instant),
                 "fork_prefix_path")
        branch = edge["toBranchId"]
        visited.add(branch)
        sequence = edge["forkAtEventSequence"]
        stamp = instant
    _require(branch == identity["branchId"] and origin["branchId"] != branch,
             "fork_path_not_current_branch")


def validate_branch_fork_lineage(context: dict[str, Any]) -> BranchForkPaths:
    """Return ONLY exact already-validated metadata locations for old identities.

    Every active SourceRef, audience, ordinary scope, scene, permission and run
    retains the existing equality checks. A similar-looking object elsewhere
    receives no exemption from this function.
    """
    inherited = context.get("inheritedSourceLineage", [])
    if not inherited:
        _require(not any("inheritedVia" in a for a in context.get("acquisitions", [])),
                 "fork_acquisition_without_source_lineage")
        _require(not any(a.get("kind") == "inherited_cognition"
                         for a in context.get("memoryRecords", [])),
                 "fork_cognition_without_source_lineage")
        return BranchForkPaths()
    identity = context["readScope"]["scope"]
    revision = context["worldPerception"]["worldRevision"]
    cutoff_at = _time(context["watermark"]["cutoffAt"])
    sources = {item["sourceId"]: item for item in context["sourceManifest"]["sources"]}
    _require(len(inherited) <= 256, "fork_source_lineage_budget")
    by_source = {}
    source_paths, scope_paths, run_paths, scene_paths = set(), set(), set(), set()
    for index, item in enumerate(inherited):
        source = item["source"]
        source_id = source["sourceId"]
        active = sources.get(source_id)
        _require(source_id not in by_source and active is not None and
                 all(source[key] == active[key]
                     for key in ("sourceId", "sourceRevision", "contentHash")),
                 "fork_source_not_exact_contributor")
        _path(item["inheritedVia"], identity, item["originScope"], revision, cutoff_at)
        # Raw provider candidates, prompts and contexts are never inherited model
        # evidence. Private authored behavior is separately bound to this actor.
        kind = source["sourceKind"]
        _require(kind in {"message", "event", "delivery", "memory",
                          "content_playtest_projection", "profile",
                          "content_approved_experiment_projection"},
                 "fork_source_kind_denied")
        if kind == "content_approved_experiment_projection":
            wrapper = context.get("contentProjection")
            _require(isinstance(wrapper, dict) and wrapper.get("ingressSource") == active,
                     "fork_approved_source_not_current_projection")
            audience = context["outputAudience"]
            participants = (audience["participantCharacterIds"]
                            if audience["kind"] == "public_scene"
                            else [context["readScope"]["observerCharacterId"]])
            _require(validate_approved_experiment_context(
                context, context["readScope"]["sceneId"], participants),
                "fork_approved_source_without_approved_projection")
        if kind == "profile":
            configuration = context.get("characterBootstrap", {}).get("source")
            _require(context.get("projectionKind") == "private" and
                     configuration == active, "fork_behavior_is_not_world_knowledge")
        origin = source["origin"]
        _require(set(origin) in (set(), {"turnId", "runId"}), "fork_origin_operation_pair")
        base = ("inheritedSourceLineage", index)
        source_paths.add(base + ("source",))
        scope_paths.add(base + ("originScope",))
        if origin:
            run_paths.add(base + ("source", "origin"))
        by_source[source_id] = item
    for index, acquisition in enumerate(context.get("acquisitions", [])):
        if "inheritedVia" not in acquisition:
            continue
        source = acquisition["source"]
        lineage = by_source.get(source["sourceId"])
        _require(lineage is not None and sources.get(source["sourceId"]) == source,
                 "fork_acquisition_source_not_contributed")
        edges = acquisition["inheritedVia"]
        _path(edges, identity, acquisition["scope"], revision, cutoff_at)
        full = lineage["inheritedVia"]
        _require(len(edges) <= len(full) and full[-len(edges):] == edges and
                 acquisition["eventSequence"] <= edges[0]["forkAtEventSequence"] and
                 _time(acquisition["acquiredAt"]) <= _time(edges[0]["snapshotCapturedAt"]),
                 "fork_acquisition_outside_actual_prefix")
        _require(context.get("projectionKind") == "private" and
                 acquisition["observerCharacterId"] ==
                 context["readScope"]["observerCharacterId"],
                 "fork_acquisition_observer_mismatch")
        _require(lineage["source"]["sourceKind"] != "profile",
                 "fork_behavior_is_not_acquisition")
        scope_paths.add(("acquisitions", index, "scope"))
    observations = {a["observationId"] for a in context.get("acquisitions", [])}
    selected_groups = {g["groupId"] for g in context.get("evidenceGroups", [])}
    for index, wrapper in enumerate(context.get("memoryRecords", [])):
        if wrapper.get("kind") != "inherited_cognition":
            continue
        memory = wrapper["memory"]
        lineage = by_source.get(wrapper["primarySourceId"])
        _require(context.get("projectionKind") == "private" and lineage is not None and
                 memory["layer"] in {"l2_session", "l3_episodic", "l4_semantic", "l5_relationship"} and
                 memory["ownerPrincipalId"] == context["outputAudience"]["principalId"] and
                 memory["observerCharacterId"] == context["readScope"]["observerCharacterId"] and
                 memory["scope"] == wrapper["originScope"], "fork_cognition_actual_private_origin")
        edges = wrapper["inheritedVia"]
        _path(edges, identity, wrapper["originScope"], revision, cutoff_at)
        full = lineage["inheritedVia"]
        _require(len(edges) <= len(full) and full[-len(edges):] == edges and
                 wrapper["primarySourceId"] in
                 {s["sourceId"] for s in memory["sourceManifest"]["sources"]},
                 "fork_cognition_source_path")
        _require(_time(memory["recordedAt"]) <= cutoff_at, "fork_cognition_future_record")
        if memory["layer"] == "l3_episodic":
            _require(memory["eventSequence"] <= edges[0]["forkAtEventSequence"] and
                     memory["observationId"] in observations,
                     "fork_cognition_unknown_observation")
        if memory["layer"] == "l5_relationship":
            _require(set(memory["basisObservationIds"]).issubset(observations),
                     "fork_relationship_unknown_basis")
        if memory["layer"] == "l4_semantic":
            _require(memory["fact"]["subjectKind"] in {"player_persona", "character_perspective"} and
                     memory["fact"]["evidenceStatus"] == wrapper["evidenceStatus"],
                     "fork_cognition_evidence_promotion")
        for key in ("evidenceGroups",):
            _require(set(memory.get(key, [])).issubset(selected_groups),
                     "fork_cognition_group_not_whole")
        base = ("memoryRecords", index)
        scope_paths.update({base + ("originScope",), base + ("memory", "scope")})
        if "sceneId" in memory:
            scene_paths.add(base + ("memory",))
    return BranchForkPaths(frozenset(source_paths), frozenset(scope_paths),
                           frozenset(run_paths), frozenset(scene_paths))
