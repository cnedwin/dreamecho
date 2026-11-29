"""Verify the independent public approved view; never retrieve author material."""
from typing import Any
import hashlib
import rfc8785
from .schema import BoundaryViolation
from .publication_ugc_context_v2 import validate_approved_experiment_context_v2, POLICY_V2


POLICY = "dreamecho.approved_experiment.public_projection.v1"


def _hash(value: Any) -> str:
    return "sha256:" + hashlib.sha256(rfc8785.dumps(value)).hexdigest()


def validate_approved_experiment_context(context: dict[str, Any], scene: str,
                                         participants: list[str]) -> bool:
    wrapper = context.get("contentProjection")
    if not isinstance(wrapper, dict) or wrapper.get("sourceKind") != "content_approved_experiment_projection":
        return False
    if wrapper.get("projection", {}).get("compilerPolicy") == POLICY_V2:
        validate_approved_experiment_context_v2(context, scene, participants)
        return True
    def require(value: bool, code: str) -> None:
        if not value:
            raise BoundaryViolation(code)
    projection = wrapper["projection"]
    origin = wrapper["origin"]
    grant = origin["grant"]
    source = wrapper["ingressSource"]
    actors = [actor["characterId"] for actor in projection["characters"]]
    scope = context["readScope"]["scope"]
    require(context.get("projectionKind") != "private" and
            context["outputAudience"]["kind"] == "public_scene" and
            projection["schemaVersion"] == "1" and
            projection["compilerPolicy"] == grant["compilerPolicy"] == POLICY,
            "approved_experiment_public_view_required")
    require(origin["kind"] == "approved_experiment_content" and
            origin["contentOwner"]["tenantId"] == scope["tenantId"] and
            origin["contentOwner"]["principalId"] == grant["authorPrincipalId"],
            "approved_experiment_actual_content_origin")
    require(scene == projection["scene"]["sceneId"] and
            len(actors) == 2 and actors == sorted(set(actors)) and
            set(actors) == set(participants) == set(context["worldPerception"]["visibleCharacterIds"]),
            "approved_experiment_actual_scene_roster")
    require(set(projection["worldStory"]) == {"background", "playerIdentity", "rules"} and
            "opening" not in projection["worldStory"],
            "approved_experiment_history_is_not_current_context")
    require(source["sourceRevision"] == 1 and
            source["contentHash"] == wrapper["sourceProjectionHash"] == grant["projectionHash"] and
            _hash(projection) == wrapper["projectionHash"] and
            any(ref == source for ref in context["sourceManifest"]["sources"]) and
            len(rfc8785.dumps(projection)) <= 131072,
            "approved_experiment_current_certified_public_source")
    require(grant["contentVersion"] == _hash({
        "kind": "dreamecho.approved_experiment.content_version.v1",
        "publicationHash": grant["publicationHash"],
        "publicationBindingHash": grant["publicationBindingHash"],
        "projectionHash": grant["projectionHash"], "compilerPolicy": POLICY}),
        "approved_experiment_content_version")
    return True
