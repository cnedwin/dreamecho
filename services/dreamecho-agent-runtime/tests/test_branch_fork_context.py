"""Historical descriptors are signed metadata, not new observation authority."""
import base64
from copy import deepcopy
import hmac
import hashlib
import json
import unittest

import rfc8785

from dreamecho_agent_runtime import context as boundary
from dreamecho_agent_runtime.policy.authorization import HMACAuthorizationVerifier
from runtime_fixtures import ROOT, NOW, HASH, CHARACTER, fixture, seal, add_evidence


KEY = b"synthetic-branch-fork-hmac-fixture-key-32-bytes"
PARENT = "de_branch_" + "1" * 26
SIBLING = "de_branch_" + "2" * 26


def signed(context, grants, dispatch):
    seal(context, dispatch)
    for grant in grants:
        body = {k: v for k, v in grant.items() if k != "proof"}
        grant["proof"] = base64.urlsafe_b64encode(hmac.digest(KEY, rfc8785.dumps(body), "sha256")).rstrip(b"=").decode()
    body = deepcopy(dispatch)
    body["sendBoundary"].pop("consumptionProofHash", None)
    dispatch["sendBoundary"]["consumptionProofHash"] = "sha256:" + hmac.digest(KEY, rfc8785.dumps(body), "sha256").hex()
    return context, grants, dispatch


def inherited(kind="private"):
    context, grants, dispatch = fixture(kind)
    group = add_evidence(context, dispatch)
    source = deepcopy(group["components"]["claim"]["source"])
    identity = context["readScope"]["scope"]
    origin = {**identity, "branchId": PARENT}
    edge = {"fromBranchId": PARENT, "toBranchId": identity["branchId"],
            "forkAtEventSequence": 10, "snapshotHash": HASH,
            "snapshotCapturedAt": "2026-10-31T00:00:00Z"}
    context["worldPerception"]["worldRevision"] = 10
    context["inheritedSourceLineage"] = [{
        "source": {"sourceId": source["sourceId"], "sourceRevision": source["sourceRevision"],
                   "contentHash": source["contentHash"], "sourceKind": "message",
                   "origin": {"turnId": "de_turn_" + "1" * 26, "runId": "de_run_" + "1" * 26}},
        "originScope": origin, "inheritedVia": [edge], "parentCertificate": HASH}]
    if kind == "private":
        context["acquisitions"] = [{"acquisitionId": "de_acquisition_" + "0" * 26,
             "observerCharacterId": CHARACTER, "source": source, "scope": deepcopy(origin),
             "acquiredAt": "2026-10-31T00:00:00Z", "eventSequence": 5,
             "acquisitionKind": "witnessed", "purposeScope": [context["readScope"]["purpose"]],
             "observationId": "de_observation_" + "0" * 26,
             "governanceRevision": deepcopy(context["governanceRevision"]),
             "lifecycle": "active", "inheritedVia": [deepcopy(edge)]}]
    return signed(context, grants, dispatch)


def cognition():
    values = inherited()
    context = values[0]
    record = json.loads((ROOT / "contracts/examples/accepted/EpisodicMemory.json").read_text())
    acquisition = context["acquisitions"][0]
    record.update(scope=deepcopy(acquisition["scope"]),
                  sourceManifest=deepcopy(context["sourceManifest"]),
                  governanceRevision=deepcopy(context["governanceRevision"]),
                  eventSequence=acquisition["eventSequence"],
                  acquisitionId=acquisition["acquisitionId"],
                  observationId=acquisition["observationId"])
    context["memoryRecords"] = [{"kind": "inherited_cognition", "memory": record,
        "originScope": deepcopy(record["scope"]),
        "inheritedVia": deepcopy(acquisition["inheritedVia"]),
        "originalRecordHash": HASH, "primarySourceId": acquisition["source"]["sourceId"],
        "evidenceStatus": "claimed"}]
    return signed(*values)


def approved_inherited():
    values = inherited("public")
    context = values[0]
    item = context["inheritedSourceLineage"][0]
    item["source"].update(sourceKind="content_approved_experiment_projection", origin={})
    active = next(s for s in context["sourceManifest"]["sources"]
                  if s["sourceId"] == item["source"]["sourceId"])
    wrapper = json.loads((ROOT / "contracts/examples/accepted/ApprovedExperimentContextProjectionV2.json").read_text())
    wrapper.update(ingressSource=deepcopy(active), sourceProjectionHash=active["contentHash"],
                   currentSceneId=context["worldPerception"]["sceneId"],
                   currentWorldRevision=context["worldPerception"]["worldRevision"])
    wrapper["projection"]["characters"][0]["characterId"] = CHARACTER
    digest = lambda v: "sha256:" + hashlib.sha256(rfc8785.dumps(v)).hexdigest()
    grant = wrapper["origin"]["grant"]
    wrapper["origin"]["contentOwner"].update(tenantId=context["readScope"]["scope"]["tenantId"],
                                            principalId=grant["authorPrincipalId"])
    grant["projectionHash"] = active["contentHash"]
    grant["contentVersion"] = digest({"kind": "dreamecho.approved_experiment.content_version.v2",
        **{k: grant[k] for k in ("publicationHash", "publicationBindingHash", "projectionHash", "compilerPolicy", "coverageHash")}})
    wrapper["projectionHash"] = digest(wrapper["projection"])
    context["contentProjection"] = wrapper
    return signed(*values)


class BranchForkContextTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.validator = boundary.CanonicalValidator(ROOT / "contracts/json-schema/dreamecho.schema.json")

    def validate(self, values):
        boundary.validate_context(self.validator, *values, now=NOW,
                                  verifier=HMACAuthorizationVerifier(KEY))

    def test_actual_parent_prefix_reaches_public_and_same_actor_with_real_hmac(self):
        for kind in ("public", "private"):
            with self.subTest(kind=kind):
                values = inherited(kind)
                original = deepcopy(values)
                self.validate(values)
                self.assertEqual(values, original)

    def test_approved_inheritance_requires_exact_current_projection(self):
        values = approved_inherited()
        self.validate(values)
        for mutate in (
            lambda c: c.pop("contentProjection"),
            lambda c: c["contentProjection"]["ingressSource"].update(sourceId="de_source_" + "2" * 26),
            lambda c: c["contentProjection"].update(sourceProjectionHash="sha256:" + "b" * 64),
            lambda c: c["contentProjection"]["origin"]["grant"].update(projectionHash="sha256:" + "b" * 64),
        ):
            values = approved_inherited()
            mutate(values[0])
            with self.assertRaises(boundary.BoundaryViolation):
                self.validate(signed(*values))

    def test_signed_parent_event_after_cutoff_is_rejected(self):
        values = inherited()
        values[0]["acquisitions"][0]["eventSequence"] = 11
        with self.assertRaises(boundary.BoundaryViolation):
            self.validate(signed(*values))

    def test_signed_sibling_scope_or_disconnected_path_is_rejected(self):
        for mutate in (
            lambda c: c["inheritedSourceLineage"][0]["originScope"].update(branchId=SIBLING),
            lambda c: c["acquisitions"][0]["scope"].update(branchId=SIBLING),
            lambda c: c["inheritedSourceLineage"][0]["inheritedVia"][0].update(toBranchId=SIBLING),
        ):
            values = inherited()
            mutate(values[0])
            with self.subTest(mutation=mutate), self.assertRaises(boundary.BoundaryViolation):
                self.validate(signed(*values))

    def test_lineage_metadata_cannot_exempt_world_scope_or_other_source_identity(self):
        for mutate in (
            lambda c: c["worldPerception"]["scope"].update(branchId=PARENT),
            lambda c: c["inheritedSourceLineage"][0]["source"].update(sourceRevision=2),
            lambda c: c["inheritedSourceLineage"][0]["source"].update(sourceKind="context"),
            lambda c: c["inheritedSourceLineage"][0]["source"].update(sourceKind="profile"),
        ):
            values = inherited()
            mutate(values[0])
            with self.subTest(mutation=mutate), self.assertRaises(boundary.BoundaryViolation):
                self.validate(signed(*values))

    def test_parent_certificate_tamper_cannot_survive_existing_hmac_hash_chain(self):
        values = inherited()
        values[0]["inheritedSourceLineage"][0]["parentCertificate"] = "sha256:" + "b" * 64
        with self.assertRaises(boundary.BoundaryViolation):
            self.validate(values)

    def test_original_acquisition_requires_its_attested_source_lineage(self):
        values = inherited()
        del values[0]["inheritedSourceLineage"]
        with self.assertRaises(boundary.BoundaryViolation):
            self.validate(signed(*values))

    def test_original_cognition_keeps_real_scope_and_actual_observation(self):
        values = cognition()
        self.validate(values)
        self.assertEqual(values[0]["memoryRecords"][0]["memory"]["scope"]["branchId"], PARENT)

    def test_signed_legacy_cognition_cannot_introduce_unknown_or_later_observation(self):
        for field, value in (("eventSequence", 11),
                             ("observationId", "de_observation_" + "1" * 26)):
            values = cognition()
            values[0]["memoryRecords"][0]["memory"][field] = value
            with self.subTest(field=field), self.assertRaises(boundary.BoundaryViolation):
                self.validate(signed(*values))


if __name__ == "__main__":
    unittest.main()
