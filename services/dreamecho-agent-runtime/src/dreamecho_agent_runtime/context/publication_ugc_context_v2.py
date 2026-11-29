"""Independent approved V2 boundary. No source reader or cross-owner lookup."""
from typing import Any
import hashlib
import rfc8785
from .schema import BoundaryViolation

POLICY_V2 = "dreamecho.approved_experiment.public_projection.v2"

def _hash(value: Any) -> str:
    return "sha256:" + hashlib.sha256(rfc8785.dumps(value)).hexdigest()

def validate_approved_experiment_context_v2(context: dict[str, Any], scene: str,
                                           participants: list[str]) -> None:
    wrapper = context["contentProjection"]
    projection, origin = wrapper["projection"], wrapper["origin"]
    grant, source = origin["grant"], wrapper["ingressSource"]
    def require(value: bool, code: str) -> None:
        if not value:
            raise BoundaryViolation(code)
    require(wrapper["viewKind"] == "current_scene_approved_v2" and
            projection["schemaVersion"] == grant["schemaVersion"] == "2" and
            projection["compilerPolicy"] == grant["compilerPolicy"] == POLICY_V2,
            "approved_v2_independent_version")
    perception, read = context["worldPerception"], context["readScope"]
    actors = [a["characterId"] for a in projection["characters"]]
    require(scene == wrapper["currentSceneId"] == perception["sceneId"] == projection["scene"]["sceneId"] and
            wrapper["currentWorldRevision"] == perception["worldRevision"] and
            1 <= len(actors) <= 32 and actors == sorted(set(actors)) and
            actors == projection["scene"]["characterIds"] and
            set(actors) == set(perception["visibleCharacterIds"]),
            "approved_v2_actual_current_scene_and_roster")
    private = context.get("projectionKind") == "private"
    if private:
        require(context["role"] == "actor" and read["kind"] == "character" and
                read["observerCharacterId"] in actors and
                participants == [read["observerCharacterId"]] and
                context["outputAudience"]["kind"] == "private_character" and
                context["outputAudience"]["observerCharacterId"] == read["observerCharacterId"],
                "approved_v2_private_read_stays_private_output")
    else:
        require(context["outputAudience"]["kind"] == "public_scene" and
                set(participants) == set(actors) and "characterBootstrap" not in context,
                "approved_v2_public_output_has_only_public_input")
    require(set(projection["worldStory"]) == {"background", "playerIdentity", "rules", "statusDefinitions"} and
            "opening" not in projection["worldStory"] and "openingPreview" not in projection and
            "scenes" not in projection,
            "approved_v2_history_and_catalog_excluded_from_current_context")
    require(origin["kind"] == "approved_experiment_content" and
            origin["contentOwner"]["tenantId"] == read["scope"]["tenantId"] and
            origin["contentOwner"]["principalId"] == grant["authorPrincipalId"] and
            source["sourceRevision"] == 1 and
            source["contentHash"] == wrapper["sourceProjectionHash"] == grant["projectionHash"] and
            _hash(projection) == wrapper["projectionHash"] and
            any(ref == source for ref in context["sourceManifest"]["sources"]) and
            len(rfc8785.dumps(projection)) <= 262144,
            "approved_v2_current_source_and_derived_view_binding")
    require(grant["contentVersion"] == _hash({
        "kind": "dreamecho.approved_experiment.content_version.v2",
        "publicationHash": grant["publicationHash"],
        "publicationBindingHash": grant["publicationBindingHash"],
        "projectionHash": grant["projectionHash"], "compilerPolicy": POLICY_V2,
        "coverageHash": grant["coverageHash"]}), "approved_v2_content_version")
