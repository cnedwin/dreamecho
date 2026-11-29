from copy import deepcopy
import unittest

from dreamecho_agent_runtime import context as boundary
from runtime_fixtures import ROOT, NOW, HASH, OTHER_CHARACTER, ExplicitTestVerifier, fixture, seal, add_evidence


class ContextPolicyTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.validator = boundary.CanonicalValidator(ROOT / "contracts/json-schema/dreamecho.schema.json")

    def validate(self, context, grants, dispatch, verifier=None):
        return boundary.validate_context(self.validator, context, grants, dispatch, now=NOW,
                                         verifier=verifier or ExplicitTestVerifier())

    def test_context_policy_boundary_exists(self):
        self.assertTrue(callable(getattr(boundary, "validate_context", None)),
                        "Context must reject schema-valid unauthorized cross-scope relationships")

    def test_accepts_three_distinct_core_compiled_projections(self):
        for kind in ("director", "public", "private"):
            with self.subTest(kind=kind):
                self.validate(*fixture(kind))

    def test_actual_whole_evidence_group_reaches_boundary_unchanged(self):
        context, grants, dispatch = fixture()
        add_evidence(context, dispatch)
        original = deepcopy(context)
        self.validate(context, grants, dispatch)
        self.assertEqual(context, original)
        self.assertEqual(context["publicEvidenceGroups"][0]["components"]["conditions"][0]["text"],
                         "Only if the gate is open.")

    def test_rejects_capability_identity_authority_and_lifetime_confusion(self):
        mutations = {
            "wrong audience": ("audience", "dreamecho-egress"),
            "wrong run": ("runId", "de_run_" + "1" * 26),
            "wrong turn": ("turnId", "de_turn_" + "1" * 26),
            "wrong agent role": ("agentRole", "director"),
            "stale fence": ("executionFence", 1),
            "stale generation": ("authorityGeneration", 1),
            "wrong sources": ("sourceVersion", "sha256:" + "b" * 64),
            "wrong budget": ("budgetVersion", "sha256:" + "b" * 64),
            "expired exactly now": ("expiresAt", "2026-10-31T00:01:00Z"),
            "not yet issued": ("issuedAt", "2026-10-31T00:02:00Z"),
            "forged proof": ("proof", "forged-proof-012345678901234567890123456789"),
        }
        for label, (key, value) in mutations.items():
            context, grants, dispatch = fixture()
            grants[0][key] = value
            with self.subTest(label=label), self.assertRaises(boundary.BoundaryViolation):
                self.validate(context, grants, dispatch)

    def test_rejects_missing_or_duplicate_grants_and_fails_closed_without_verifier(self):
        context, grants, dispatch = fixture()
        for offered in ([], grants[:1], grants + [deepcopy(grants[0])]):
            with self.subTest(count=len(offered)), self.assertRaises(boundary.BoundaryViolation):
                self.validate(context, offered, dispatch)
        with self.assertRaises(boundary.BoundaryViolation):
            boundary.validate_context(self.validator, context, grants, dispatch, now=NOW)

    def test_rejects_schema_valid_nested_cross_scope_observer_purpose_and_audience(self):
        mutations = [
            lambda c: c["worldPerception"]["scope"].update(branchId="de_branch_" + "1" * 26),
            lambda c: c["worldPerception"].update(observerCharacterId=OTHER_CHARACTER),
            lambda c: c["worldPerception"].update(sceneId="de_scene_" + "1" * 26),
            lambda c: c["profileSlice"]["readScope"].update(observerCharacterId=OTHER_CHARACTER),
            lambda c: c["profileSlice"].update(purpose="export"),
            lambda c: c["profileSlice"]["audience"].update(observerCharacterId=OTHER_CHARACTER),
            lambda c: c["readScope"].update(permissions=["metadata.read"]),
            lambda c: c["contextReceipt"].update(contextId="de_context_" + "1" * 26),
            lambda c: c["delta"]["toWatermark"].update(sourceSequence=1),
        ]
        for index, mutate in enumerate(mutations):
            context, grants, dispatch = fixture("private")
            mutate(context)
            seal(context, dispatch)
            with self.subTest(index=index), self.assertRaises(boundary.BoundaryViolation):
                self.validate(context, grants, dispatch)

    def test_rejects_missing_extra_mismatched_and_duplicate_source_closure(self):
        for mode in ("missing", "extra", "revised", "duplicate"):
            context, grants, dispatch = fixture()
            group = add_evidence(context, dispatch)
            source = deepcopy(group["sourceManifest"]["sources"][0])
            if mode == "missing":
                group["sourceManifest"]["sources"] = []
            elif mode == "extra":
                source["sourceId"] = "de_source_" + "1" * 26
                context["sourceManifest"]["sources"].append(source)
            elif mode == "revised":
                group["components"]["conditions"][0]["source"]["sourceRevision"] = 2
            else:
                context["sourceManifest"]["sources"].append(source)
            context["contextReceipt"]["sourceManifest"] = deepcopy(context["sourceManifest"])
            dispatch["sourceManifest"] = deepcopy(context["sourceManifest"])
            seal(context, dispatch)
            with self.subTest(mode=mode), self.assertRaises(boundary.BoundaryViolation):
                self.validate(context, grants, dispatch)

    def test_rejects_partial_group_or_budget_splitting_receipt(self):
        for mode in ("missing condition", "excluded included", "missing selected", "wrong selection source"):
            context, grants, dispatch = fixture()
            add_evidence(context, dispatch)
            selection = context["contextReceipt"]["selections"][0]
            if mode == "missing condition":
                del context["publicEvidenceGroups"][0]["components"]["conditions"]
            elif mode == "excluded included":
                selection.update(disposition="excluded", reason="budget_whole_group_excluded")
            elif mode == "missing selected":
                context["publicEvidenceGroups"] = []
            else:
                selection["sourceRefs"] = []
            seal(context, dispatch)
            with self.subTest(mode=mode), self.assertRaises(boundary.BoundaryViolation):
                self.validate(context, grants, dispatch)

    def test_rejects_changed_body_even_when_receipt_hash_was_not_updated(self):
        context, grants, dispatch = fixture()
        context["worldPerception"]["allowedActions"] = ["say"]
        with self.assertRaises(boundary.BoundaryViolation):
            self.validate(context, grants, dispatch)

    def test_public_projection_denies_private_body_permission_at_every_nested_scope(self):
        for kind in ("public", "director"):
            context, grants, dispatch = fixture(kind)
            add_evidence(context, dispatch)
            context["publicEvidenceGroups"][0]["scope"]["permissions"].append("private_body.read")
            seal(context, dispatch)
            with self.subTest(kind=kind), self.assertRaises(boundary.BoundaryViolation):
                self.validate(context, grants, dispatch)

    def test_public_evidence_observers_cannot_expand_the_public_audience(self):
        context, grants, dispatch = fixture()
        add_evidence(context, dispatch)["scope"]["observerCharacterIds"].append(OTHER_CHARACTER)
        seal(context, dispatch)
        with self.assertRaises(boundary.BoundaryViolation):
            self.validate(context, grants, dispatch)

    def test_private_actor_profile_slice_cannot_give_another_character_an_audience(self):
        context, grants, dispatch = fixture("private")
        public = fixture()[0]["outputAudience"]
        public["participantCharacterIds"] = [OTHER_CHARACTER]
        context["profileSlice"]["audience"] = public
        seal(context, dispatch)
        with self.assertRaises(boundary.BoundaryViolation):
            self.validate(context, grants, dispatch)

    def test_rejects_unsent_unknown_expired_or_forged_dispatch(self):
        mutations = [lambda d: d.update(status="authorized"), lambda d: d.update(status="unknown"),
                     lambda d: d.update(expiresAt="2026-10-31T00:01:00Z"),
                     lambda d: d["sendBoundary"].update(consumedFence=1),
                     lambda d: d["sendBoundary"].update(consumedAuthorityGeneration=1),
                     lambda d: d["sendBoundary"].update(consumedAt="2026-10-31T00:02:00Z"),
                     lambda d: d["sendBoundary"].update(consumptionProofHash="sha256:" + "b" * 64),
                     lambda d: d.update(requestHash="sha256:" + "b" * 64)]
        for index, mutate in enumerate(mutations):
            context, grants, dispatch = fixture()
            mutate(dispatch)
            with self.subTest(index=index), self.assertRaises(boundary.BoundaryViolation):
                self.validate(context, grants, dispatch)
