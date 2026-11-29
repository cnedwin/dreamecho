"""Defensive checks on Core-compiled projections. This module never retrieves data."""
from copy import deepcopy
from datetime import datetime, timezone
import hashlib
from typing import Any, Mapping, Sequence

import rfc8785

from dreamecho_agent_runtime.policy.authorization import AuthorizationVerifier
from .schema import BoundaryViolation, CanonicalValidator
from .branch_fork_validation import validate_branch_fork_lineage
from .publication_ugc_context import validate_approved_experiment_context


def canonical_hash(value: Any) -> str:
    """SHA256 of RFC8785 JCS UTF-8 bytes; arrays retain their meaningful order."""
    try:
        encoded = rfc8785.dumps(value)
    except (ValueError, TypeError, UnicodeError):
        raise BoundaryViolation("invalid_json") from None
    return "sha256:" + hashlib.sha256(encoded).hexdigest()


def context_hash(context: Mapping[str, Any]) -> str:
    body = deepcopy(context)
    body["contextReceipt"].pop("contextHash", None)
    return canonical_hash(body)


def request_hash(context: Mapping[str, Any], dispatch: Mapping[str, Any],
                 working_intent: Mapping[str, Any] | None = None,
                 execution_manifest: Mapping[str, Any] | None = None) -> str:
    omitted = {"requestHash", "status", "authorizedAt", "expiresAt", "sendBoundary"}
    body = {"contextPack": context,
            "dispatch": {k: v for k, v in dispatch.items() if k not in omitted}}
    if working_intent is not None or execution_manifest is not None:
        _require(working_intent is not None and execution_manifest is not None, "working_input_incomplete")
        body.update(currentWorkingIntent=working_intent, executionSourceManifest=execution_manifest)
    return canonical_hash(body)


def _require(condition: bool, code: str) -> None:
    if not condition:
        raise BoundaryViolation(code)


def _time(value: str) -> datetime:
    return datetime.fromisoformat(value.replace("Z", "+00:00"))


def _source_map(sources: Sequence[dict[str, Any]]) -> dict[str, dict[str, Any]]:
    result = {}
    for source in sources:
        identity = source["sourceId"]
        _require(identity not in result, "duplicate_source")
        result[identity] = source
    return result


def _walk(value: Any):
    if isinstance(value, dict):
        yield value
        for child in value.values():
            yield from _walk(child)
    elif isinstance(value, list):
        for child in value:
            yield from _walk(child)


def _validate_memory_record_versions(validator: CanonicalValidator, context: dict[str, Any]) -> None:
    """Admit the explicit L3 V2 branch without widening the legacy L3 shape."""
    for node in _walk(context):
        if "memoryId" not in node or node.get("layer") != "l3_episodic":
            continue
        if "schemaVersion" not in node:
            validator.validate("EpisodicMemory", node)
        else:
            _require(node["schemaVersion"] == "2", "episodic_memory_version_denied")
            validator.validate("EpisodicMemoryV2", node)


def _validate_sources(context: dict[str, Any]) -> None:
    manifest = context["sourceManifest"]
    root_sources = _source_map(manifest["sources"])
    receipt = context["contextReceipt"]
    _require(receipt["sourceManifest"] == manifest, "receipt_sources")
    observed = {}
    # Receipt selection exclusions are audit metadata, never model evidence bodies.
    body = {k: v for k, v in context.items() if k not in {"sourceManifest", "contextReceipt"}}
    fork_paths = validate_branch_fork_lineage(context)
    for path, node in _walk_paths(body):
        if {"sourceId", "sourceRevision", "contentHash"}.issubset(node) and path not in fork_paths.source_metadata:
            source_id = node["sourceId"]
            _require(root_sources.get(source_id) == node, "source_closure_mismatch")
            observed[source_id] = node
        if {"manifestHash", "sources", "governanceRevision"}.issubset(node):
            _source_map(node["sources"])
    _require(observed == root_sources, "source_closure_not_exact")
    groups = context.get("evidenceGroups", context.get("publicEvidenceGroups", []))
    groups_by_id = {}
    for group in groups:
        group_id = group["groupId"]
        _require(group_id not in groups_by_id, "duplicate_evidence_group")
        groups_by_id[group_id] = group
        component_sources = {}
        for node in _walk(group["components"]):
            if "sourceId" in node:
                previous = component_sources.setdefault(node["sourceId"], node)
                _require(previous == node, "evidence_source_revision_conflict")
        _require(component_sources == _source_map(group["sourceManifest"]["sources"]),
                 "evidence_group_not_whole")
    selected = set()
    selection_ids = set()
    for selection in receipt["selections"]:
        group_id = selection["groupId"]
        _require(group_id not in selection_ids, "duplicate_evidence_selection")
        selection_ids.add(group_id)
        if selection["disposition"] == "selected":
            _require(selection["reason"] in {"required", "relevant"}, "invalid_selected_reason")
            _require(group_id in groups_by_id, "selected_group_missing")
            _require(_source_map(selection["sourceRefs"]) ==
                     _source_map(groups_by_id[group_id]["sourceManifest"]["sources"]),
                     "selection_not_whole")
            selected.add(group_id)
        else:
            _require(group_id not in groups_by_id and selection["reason"] not in {"required", "relevant"},
                     "excluded_group_included")
    _require(selected == set(groups_by_id), "unreceipted_evidence")
    for node in _walk(body):
        if node.get("layer") == "l3_episodic" and node.get("schemaVersion") == "2":
            # The groups above were already admitted whole, with their exact
            # source manifests and explicit receipt selections. A memory record
            # cannot introduce a missing/excluded group by naming its ID.
            _require(set(node["evidenceGroups"]).issubset(selected),
                     "episodic_memory_group_not_selected")



def _walk_paths(value: Any, path: tuple = ()):
    """Keep exact locations; a repeated key or equal-looking object is no right."""
    if isinstance(value, dict):
        yield path, value
        for key, child in value.items():
            yield from _walk_paths(child, path + (key,))
    elif isinstance(value, list):
        for index, child in enumerate(value):
            yield from _walk_paths(child, path + (index,))


def _validate_current_scene_v5(context: dict[str, Any], wrapper: dict[str, Any],
                                scene: str, participants: Sequence[str]) -> None:
    """Validate the signed Core-derived view, without claiming a full-body hash.

    Core verified the complete immutable source before selecting this view.
    Runtime has neither a source reader nor any permission to retrieve another
    scene. The exact ordinary scene checks below remain active for every node.
    """
    projection = wrapper["projection"]
    _require(wrapper.get("viewKind") == "current_scene_v5" and
             wrapper.get("sourceKind") == "content_playtest_projection" and
             projection.get("schemaVersion") == "5" and
             projection.get("compilerPolicy") == "dreamecho.private_playtest.public_projection.v5" and
             context["outputAudience"]["kind"] == "public_scene",
             "current_scene_v5_scope")
    perception = context["worldPerception"]
    revision = wrapper["currentWorldRevision"]
    _require(wrapper["currentSceneId"] == scene == perception["sceneId"] == projection["scene"]["sceneId"] and
             type(revision) is int and revision >= 0 and revision == perception["worldRevision"],
             "current_scene_v5_actual_world")
    actors = [actor["characterId"] for actor in projection["characters"]]
    declared = projection["scene"]["characterIds"]
    visible = perception["visibleCharacterIds"]
    _require(1 <= len(actors) <= 32 and len(actors) == len(set(actors)) and
             len(declared) == len(set(declared)) == len(actors) and
             len(participants) == len(set(participants)) == len(actors) and
             len(visible) == len(set(visible)) == len(actors) and
             set(actors) == set(declared) == set(participants) == set(visible),
             "current_scene_v5_complete_visible_roster")
    source = wrapper["ingressSource"]
    version = wrapper["origin"]["version"]
    _require(source["sourceRevision"] == 1 and
             wrapper["sourceProjectionHash"] == source["contentHash"] == version["projectionHash"] and
             _source_map(context["sourceManifest"]["sources"]).get(source["sourceId"]) == source and
             version["compilerPolicy"] == projection["compilerPolicy"] and
             version["capabilityHash"] == canonical_hash(projection["compatibilityRequirements"]) and
             wrapper["projectionHash"] == canonical_hash(projection),
             "current_scene_v5_source_and_derived_binding")
    preview = projection["openingPreview"]
    # Source entry eligibility is a Core selection fact, bound by ContextPack
    # HMAC. This metadata never becomes an observation, acquisition or event.
    _require(preview is None or revision == 0 and preview["kind"] == "authored_preview",
             "current_scene_v5_authored_opening_preview")


def _public_scene_catalog_paths(context: dict[str, Any], scene: str,
                                participants: Sequence[str]) -> frozenset[tuple]:
    """V4's two static public source nodes are catalog metadata, never events.

    ContextPack schema, actual dispatch/grant proofs, context/request hashes are
    checked before this helper. Complete source closure remains checked after it.
    No WorldPerception, private body, observation, profile, acquisition or any
    other same-named key is exempted from the ordinary current-scene equality.
    """
    wrapper = context.get("contentProjection")
    if not isinstance(wrapper, dict):
        return frozenset()
    if validate_approved_experiment_context(context, scene, list(participants)):
        return frozenset()  # Only this actual current public scene; no catalog exemption.
    projection = wrapper.get("projection")
    if wrapper.get("viewKind") == "current_scene_v5":
        _validate_current_scene_v5(context, wrapper, scene, participants)
        return frozenset()  # No catalog path or current-scene equality exemption.
    if isinstance(projection, dict) and projection.get("compilerPolicy") == "dreamecho.private_playtest.public_projection.v5":
        raise BoundaryViolation("current_scene_v5_derived_view_required")
    if not isinstance(projection, dict) or projection.get("compilerPolicy") != "dreamecho.private_playtest.public_projection.v4":
        return frozenset()
    _require(projection.get("schemaVersion") == "4" and
             context.get("projectionKind") != "private" and
             context["outputAudience"]["kind"] == "public_scene" and
             wrapper.get("sourceKind") == "content_playtest_projection", "public_scene_catalog_scope")
    _require(projection["nextScene"]["kind"] == "conditional_preview", "public_scene_catalog_preview")
    first, following = projection["scene"]["sceneId"], projection["nextScene"]["sceneId"]
    _require(first != following and scene in {first, following}, "public_scene_catalog_current")
    actors = [actor["characterId"] for actor in projection["characters"]]
    _require(len(actors) == 2 and actors == sorted(set(actors)) and
             len(participants) == 2 and set(actors) == set(participants) and
             set(context["worldPerception"]["visibleCharacterIds"]) == set(actors),
             "public_scene_catalog_roster")
    source = wrapper["ingressSource"]
    version = wrapper["origin"]["version"]
    projection_hash = canonical_hash(projection)
    _require(len(rfc8785.dumps(projection)) <= 65536 and
             source["sourceRevision"] == 1 and source["contentHash"] == projection_hash and
             _source_map(context["sourceManifest"]["sources"]).get(source["sourceId"]) == source and
             version["compilerPolicy"] == projection["compilerPolicy"] and
             version["projectionHash"] == projection_hash and
             version["castHash"] == canonical_hash(projection["characters"]) and
             version["capabilityHash"] == canonical_hash(projection["compatibilityRequirements"]),
             "public_scene_catalog_source_binding")
    return frozenset({("contentProjection", "projection", "scene"),
                      ("contentProjection", "projection", "nextScene")})


def _validate_character_bootstrap(context: dict[str, Any]) -> None:
    """Authored behavior is readable configuration, never acquired knowledge.

    Core selected the source for this actual private observer and signed the
    complete ContextPack. Runtime does not retrieve a source, mint acquisition,
    or convert a private input into public disclosure authority.
    """
    if "characterBootstrap" not in context:
        return
    bootstrap = context["characterBootstrap"]
    scope, audience = context["readScope"], context["outputAudience"]
    actor = scope.get("observerCharacterId")
    _require(context.get("role") == "actor" and
             context.get("projectionKind") == "private" and
             scope["kind"] == "character" and audience["kind"] == "private_character" and
             actor == bootstrap["characterId"] == audience["observerCharacterId"] and
             {"metadata.read", "private_body.read", "generation.use"}.issubset(scope["permissions"]),
             "character_bootstrap_actual_private_observer")
    sources = _source_map(context["sourceManifest"]["sources"])
    configuration = bootstrap["source"]
    _require(bootstrap["kind"] == "authored_character_configuration" and
             sources.get(configuration["sourceId"]) == configuration,
             "character_bootstrap_actual_configuration_source")
    acquisitions = context["acquisitions"]
    _require(not any(item["source"]["sourceId"] == configuration["sourceId"]
                     for item in acquisitions), "character_configuration_is_not_acquisition")
    initial = bootstrap["initialKnowledgeSources"]
    ids = [source["sourceId"] for source in initial]
    _require(len(initial) <= 64 and len(ids) == len(set(ids)) and
             configuration["sourceId"] not in ids, "character_bootstrap_initial_source_set")
    for source in initial:
        _require(sources.get(source["sourceId"]) == source and
                 any(item["source"] == source and
                     item["observerCharacterId"] == actor and
                     item["acquisitionKind"] == "initial_knowledge" and
                     item["lifecycle"] == "active" and
                     scope["purpose"] in item["purposeScope"] and
                     isinstance(item["observationId"], str) and bool(item["observationId"])
                     for item in acquisitions), "character_bootstrap_actual_initial_acquisition")


def _validate_relationships(context: dict[str, Any]) -> None:
    scope = context["readScope"]
    audience = context["outputAudience"]
    identity = scope["scope"]
    scene = scope["sceneId"]
    observer = scope.get("observerCharacterId")
    purpose = scope["purpose"]
    _require(purpose in {"story_generation", "character_response"}, "generation_purpose_denied")
    _require("generation.use" in scope["permissions"], "generation_permission_denied")
    private = context.get("projectionKind") == "private"
    if private:
        _require("private_body.read" in scope["permissions"], "private_body_permission_denied")
    if audience["kind"] == "public_scene":
        participants = audience["participantCharacterIds"]
        _require(len(participants) == len(set(participants)), "duplicate_participant")
        if observer is not None:
            _require(observer in participants, "actor_outside_audience")
    else:
        participants = [observer]
        _require(audience["observerCharacterId"] == observer, "private_observer_mismatch")
    principal = audience.get("principalId")
    catalog_paths = _public_scene_catalog_paths(context, scene, participants)
    fork_paths = validate_branch_fork_lineage(context)
    for path, node in _walk_paths(context):
        if "tenantId" in node:
            _require(node["tenantId"] == identity["tenantId"], "tenant_mismatch")
        if {"tenantId", "instanceId", "branchId"}.issubset(node) and path not in fork_paths.scope_metadata:
            _require(node == identity, "scope_mismatch")
        if "sceneId" in node and path not in catalog_paths and path not in fork_paths.scene_metadata:
            _require(node["sceneId"] == scene, "scene_mismatch")
        if "observerCharacterId" in node:
            _require(observer is not None and node["observerCharacterId"] == observer,
                     "observer_mismatch")
        if "observerCharacterIds" in node:
            ids = node["observerCharacterIds"]
            _require(len(ids) == len(set(ids)) and set(ids).issubset(participants), "observer_set_mismatch")
        if "participantCharacterIds" in node:
            ids = node["participantCharacterIds"]
            _require(len(ids) == len(set(ids)) and set(ids).issubset(participants), "audience_expansion_denied")
        if "permissions" in node:
            _require(len(node["permissions"]) == len(set(node["permissions"])) and
                     set(node["permissions"]).issubset(scope["permissions"]), "permission_expansion_denied")
            if not private:
                _require("private_body.read" not in node["permissions"], "public_private_permission_denied")
        if "purpose" in node:
            _require(node["purpose"] == purpose, "purpose_mismatch")
        if "purposeScope" in node:
            _require(purpose in node["purposeScope"], "acquisition_purpose_denied")
        if node.get("kind") == "principal":
            _require(private and node["principalId"] == principal, "principal_mismatch")
        if node.get("kind") == "private_character":
            _require((private and node == audience) or (path == ("personaLearning", "outputAudience") and node == context.get("personaLearning", {}).get("outputAudience")), "private_audience_mismatch")
        if "lifecycle" in node:
            _require(node["lifecycle"] == "active", "inactive_source_body")
        if "runId" in node and path not in fork_paths.run_metadata:
            _require(node["runId"] == context["runId"], "nested_run_mismatch")
    receipt = context["contextReceipt"]
    _require(receipt["contextId"] == context["contextId"], "receipt_context_mismatch")
    _require(receipt["watermark"] == context["watermark"] == context["delta"]["toWatermark"],
             "watermark_mismatch")
    _require(receipt["governanceRevision"] == context["governanceRevision"] == scope["governanceRevision"],
             "governance_mismatch")
    invalidated = set(context["delta"]["invalidatedSourceIds"])
    _require(not invalidated.intersection(s["sourceId"] for s in context["sourceManifest"]["sources"]),
             "invalidated_source_included")


def _validate_working_input(validator: CanonicalValidator, context: dict[str, Any],
                            working: dict[str, Any], manifest: dict[str, Any]) -> None:
    """Current input is an explicitly scoped contribution, never a committed ContextPack body."""
    validator.validate("WorkingTurnIntent", working)
    validator.validate("SourceManifest", manifest)
    for key in ("turnId", "readScope", "outputAudience"):
        _require(working[key] == context[key], "working_context_mismatch")
    source = working["source"]
    _require(source["contentHash"] == canonical_hash(working["intent"]), "working_content_hash_mismatch")
    # Each source carries its own dependency certificate; a new source revision
    # need not equal the scope-wide admission gate. The exact source certificate
    # is bound below by the combined manifest and verified Core authorization.
    _require(context["governanceRevision"] == manifest["governanceRevision"],
             "working_governance_mismatch")
    _require(source["sourceId"] not in context["delta"]["invalidatedSourceIds"], "working_source_invalidated")
    if "sceneId" in working["intent"]:
        _require(working["intent"]["sceneId"] == context["readScope"]["sceneId"], "working_scene_mismatch")
    sources = _source_map(context["sourceManifest"]["sources"])
    previous = sources.setdefault(source["sourceId"], source)
    _require(previous == source, "working_source_revision_conflict")
    # Reject duplicates even when a caller attempts to camouflage a conflicting revision.
    _source_map(manifest["sources"])
    expected = {"sources": sorted(sources.values(), key=lambda value: value["sourceId"]),
                "governanceRevision": context["governanceRevision"]}
    expected["manifestHash"] = canonical_hash(expected)
    _require(manifest == expected, "execution_source_closure_mismatch")


def validate_context(validator: CanonicalValidator, context: dict[str, Any],
                     grants: Sequence[dict[str, Any]], dispatch: dict[str, Any], *, now: datetime,
                     verifier: AuthorizationVerifier | None = None,
                     working_intent: dict[str, Any] | None = None,
                     execution_manifest: dict[str, Any] | None = None) -> None:
    """Accept only already compiled, proof-verified, audience-bound Core projections."""
    _require(verifier is not None, "authorization_verifier_required")
    _require(now.tzinfo is not None and now.utcoffset() is not None, "aware_clock_required")
    now = now.astimezone(timezone.utc)
    validator.validate("ContextPack", context)
    validator.validate("DispatchAuthorization", dispatch)
    if working_intent is not None or execution_manifest is not None:
        _require(working_intent is not None and execution_manifest is not None, "working_input_incomplete")
        _validate_working_input(validator, context, working_intent, execution_manifest)
    contribution_manifest = execution_manifest if execution_manifest is not None else context["sourceManifest"]
    _require(dispatch["status"] == "sent", "dispatch_not_consumed")
    try:
        dispatch_verified = verifier.verify_dispatch(deepcopy(dispatch)) is True
    except Exception:
        raise BoundaryViolation("dispatch_verification_failed") from None
    _require(dispatch_verified, "dispatch_proof_invalid")
    _require(_time(dispatch["authorizedAt"]) <= _time(dispatch["sendBoundary"]["consumedAt"]) <= now <
             _time(dispatch["expiresAt"]), "dispatch_expired_or_future")
    marker = dispatch["sendBoundary"]
    _require(marker["consumedFence"] == dispatch["executionFence"] and
             marker["consumedAuthorityGeneration"] == dispatch["authorityGeneration"], "send_fence_mismatch")
    for key in ("runId", "turnId", "readScope", "outputAudience", "governanceRevision"):
        _require(dispatch[key] == context[key], "dispatch_context_mismatch")
    _require(dispatch["sourceManifest"] == contribution_manifest, "dispatch_source_mismatch")
    _require(context["contextReceipt"]["contextHash"] == context_hash(context), "context_hash_mismatch")
    _require(dispatch["requestHash"] == request_hash(context, dispatch, working_intent, execution_manifest),
             "request_hash_mismatch")
    _require(dispatch["budget"]["budgetVersion"] == context["contextReceipt"]["budgetVersion"],
             "dispatch_budget_mismatch")
    actions = set()
    capabilities = set()
    for grant in grants:
        validator.validate("RuntimeCapabilityGrant", grant)
        _require(grant["capabilityId"] not in capabilities and grant["action"] not in actions,
                 "duplicate_capability")
        capabilities.add(grant["capabilityId"])
        actions.add(grant["action"])
        try:
            grant_verified = verifier.verify_grant(deepcopy(grant)) is True
        except Exception:
            raise BoundaryViolation("capability_verification_failed") from None
        _require(grant_verified, "capability_proof_invalid")
        _require(_time(grant["issuedAt"]) <= now < _time(grant["expiresAt"]), "capability_expired_or_future")
        for key in ("runId", "turnId"):
            _require(grant[key] == context[key], "capability_context_mismatch")
        _require(grant["agentRole"] == context["role"], "capability_role_mismatch")
        for key in ("executionFence", "authorityGeneration"):
            _require(grant[key] == dispatch[key], "capability_authority_mismatch")
        _require(grant["sourceVersion"] == contribution_manifest["manifestHash"] and
                 grant["budgetVersion"] == context["contextReceipt"]["budgetVersion"],
                 "capability_source_or_budget_mismatch")
    _require({"context.read", "proposal.submit"}.issubset(actions), "capability_missing")
    _validate_relationships(context)
    _validate_character_bootstrap(context)
    _validate_memory_record_versions(validator, context)
    _validate_sources(context)
