from copy import deepcopy
from dataclasses import FrozenInstanceError
from datetime import datetime, timezone
from concurrent.futures import ThreadPoolExecutor
import json
import unittest

from dreamecho_agent_runtime import execution
from dreamecho_agent_runtime import model_adapters
from dreamecho_agent_runtime.context import CanonicalValidator
from runtime_fixtures import ROOT, NOW, CHARACTER, OTHER_CHARACTER, ExplicitTestVerifier, fixture, seal, add_evidence


class SerialExecutionTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.validator = CanonicalValidator(ROOT / "contracts/json-schema/dreamecho.schema.json")

    def executor(self, provider=None, **options):
        return execution.RuntimeExecutor(provider=provider or model_adapters.DeterministicFixtureProvider(),
                                         validator=self.validator, now=lambda: NOW,
                                         verifier=ExplicitTestVerifier(), development_mode=True, **options)

    def step(self, kind="public", suffix="0"):
        context, grants, dispatch = fixture(kind, suffix)
        return execution.ActorStep(context_pack=context, capability_grants=grants,
                                   sent_dispatch=dispatch, expected_world_revision=0)

    def test_serial_execution_boundary_exists(self):
        self.assertTrue(callable(getattr(execution, "RuntimeExecutor", None)),
                        "Runtime must enforce serial admission before provider generation")

    def test_fixture_execution_returns_immutable_canonical_proposal_only(self):
        step = self.step()
        result = self.executor().execute([step])
        self.assertEqual(result.status, "proposed")
        self.assertTrue(result.fixture_only)
        self.assertEqual(len(result.proposals), 1)
        proposal = result.proposals[0]
        self.validator.validate("RunProposal", proposal.to_wire())
        wire = proposal.to_wire()
        self.assertEqual(wire["stepId"], "actor-0")
        self.assertEqual(wire["items"][0]["kind"], "dialogue")
        self.assertEqual(wire["items"][0]["text"], "Development fixture response.")
        self.assertEqual(wire["items"][0]["speakerCharacterId"], CHARACTER)
        wire["items"][0]["text"] = "changed"
        self.assertEqual(proposal.to_wire()["items"][0]["text"], "Development fixture response.")
        with self.assertRaises(FrozenInstanceError):
            proposal.wire_json = "{}"

    def test_fixture_adapter_requires_explicit_development_mode(self):
        engine = execution.RuntimeExecutor(provider=model_adapters.DeterministicFixtureProvider(),
                                           validator=self.validator, now=lambda: NOW,
                                           verifier=ExplicitTestVerifier())
        result = engine.execute([self.step()])
        self.assertEqual(result.status, "rejected")
        self.assertEqual(result.attempted_provider_call_ids, ())

    def test_public_fixture_emits_one_finite_actor_hint_without_another_dispatch(self):
        result = self.executor().execute([self.step()])
        self.assertEqual(result.status, "proposed")
        self.assertEqual(len(result.attempted_provider_call_ids), 1)
        items = result.proposals[0].to_wire()["items"]
        self.assertEqual(items[0]["kind"], "dialogue")
        self.assertEqual([item for item in items if item["kind"] == "presentation_intent"], [{
            "kind": "presentation_intent", "speakerCharacterId": CHARACTER,
            "expression": "smile", "gesture": "nod", "intensity": 67,
        }])
        self.validator.validate("RunProposal", result.proposals[0].to_wire())

    def test_private_fixture_does_not_generate_a_public_stage_direction(self):
        result = self.executor().execute([self.step("private")])
        self.assertEqual(result.status, "proposed")
        self.assertEqual(len(result.attempted_provider_call_ids), 1)
        self.assertEqual([item["kind"] for item in result.proposals[0].to_wire()["items"]], ["dialogue"])

    def test_invalid_later_step_preflight_prevents_first_provider_purchase(self):
        first, second = self.step(), self.step(suffix="1")
        second.context_pack["worldPerception"]["observerCharacterId"] = OTHER_CHARACTER
        seal(second.context_pack, second.sent_dispatch)
        result = self.executor().execute([first, second])
        self.assertEqual(result.status, "rejected")
        self.assertEqual(result.proposals, ())
        self.assertEqual(result.attempted_provider_call_ids, ())

    def test_schema_invalid_step_id_is_never_reflected_in_errors(self):
        for later_step in (False, True):
            for value in ({"private_body": "private secret body"}, ["private secret body"],
                          "private secret body" * 4):
                with self.subTest(later_step=later_step, value_type=type(value).__name__):
                    invalid = self.step(suffix="1")
                    invalid.sent_dispatch["stepId"] = value
                    steps = [self.step(), invalid] if later_step else [invalid]
                    result = self.executor().execute(steps)
                    self.assertEqual(result.status, "rejected")
                    self.assertEqual(result.error_code, "schema_invalid")
                    self.assertEqual(result.attempted_provider_call_ids, ())
                    self.assertIsNone(result.failed_step_id)
                    self.assertNotIn("private secret body", repr(result))

    def test_unverified_dispatch_step_id_is_never_reflected_in_errors(self):
        step = self.step()
        step.sent_dispatch["stepId"] = "private secret body"
        step.sent_dispatch["sendBoundary"]["consumptionProofHash"] = "sha256:" + "b" * 64
        seal(step.context_pack, step.sent_dispatch)
        result = self.executor().execute([step])
        self.assertEqual(result.status, "rejected")
        self.assertEqual(result.error_code, "dispatch_proof_invalid")
        self.assertEqual(result.attempted_provider_call_ids, ())
        self.assertIsNone(result.failed_step_id)
        self.assertNotIn("private secret body", repr(result))

    def test_second_actor_failure_discards_first_candidate(self):
        class PartialFailure(model_adapters.DeterministicFixtureProvider):
            def generate(self, request):
                if request.step_id == "actor-1":
                    raise model_adapters.ProviderFailure("private body must never leak")
                return super().generate(request)
        result = self.executor(PartialFailure()).execute([self.step(), self.step(suffix="1")])
        self.assertEqual(result.status, "provider_failed")
        self.assertEqual(result.proposals, ())
        self.assertEqual(result.failed_step_id, "actor-1")
        self.assertEqual(len(result.attempted_provider_call_ids), 2)
        self.assertNotIn("private body", repr(result))

    def test_unknown_provider_outcome_cannot_repurchase_same_step_with_new_dispatch(self):
        class TimeoutProvider(model_adapters.DeterministicFixtureProvider):
            def generate(self, request):
                raise TimeoutError("private provider payload")
        engine = self.executor(TimeoutProvider())
        first = self.step()
        result = engine.execute([first])
        self.assertEqual(result.status, "provider_unknown")
        self.assertEqual(result.proposals, ())
        next_step = self.step(suffix="1")
        next_step.sent_dispatch["stepId"] = "actor-0"
        seal(next_step.context_pack, next_step.sent_dispatch)
        replay = engine.execute([next_step])
        self.assertEqual(replay.status, "rejected")
        self.assertEqual(replay.attempted_provider_call_ids, ())
        self.assertNotIn("private provider", repr(result))

    def test_unknown_provider_blocks_replanning_the_same_run(self):
        class TimeoutProvider(model_adapters.DeterministicFixtureProvider):
            def generate(self, request):
                raise TimeoutError()
        engine = self.executor(TimeoutProvider())
        self.assertEqual(engine.execute([self.step()]).status, "provider_unknown")
        replanned = self.step(suffix="1")
        replanned.sent_dispatch["planRevision"] = 1
        seal(replanned.context_pack, replanned.sent_dispatch)
        result = engine.execute([replanned])
        self.assertEqual(result.status, "rejected")
        self.assertEqual(result.attempted_provider_call_ids, ())

    def test_parallel_callers_cannot_send_same_dispatch_twice(self):
        engine = self.executor()
        step = self.step()
        with ThreadPoolExecutor(max_workers=2) as pool:
            results = list(pool.map(lambda _: engine.execute([step]), range(2)))
        self.assertCountEqual([r.status for r in results], ["proposed", "rejected"])
        self.assertEqual(sum(len(r.attempted_provider_call_ids) for r in results), 1)

    def test_expiration_between_actor_steps_discards_batch_without_second_purchase(self):
        ticks = iter([NOW, NOW, NOW, datetime(2026, 10, 31, 1, 0, tzinfo=timezone.utc)])
        engine = execution.RuntimeExecutor(provider=model_adapters.DeterministicFixtureProvider(),
                                           validator=self.validator, now=lambda: next(ticks),
                                           verifier=ExplicitTestVerifier(), development_mode=True)
        result = engine.execute([self.step(), self.step(suffix="1")])
        self.assertEqual(result.status, "provider_failed")
        self.assertEqual(result.proposals, ())
        self.assertEqual(len(result.attempted_provider_call_ids), 1)

    def test_verifier_exception_never_exposes_private_error_text(self):
        from dreamecho_agent_runtime.context import BoundaryViolation
        class BrokenVerifier(ExplicitTestVerifier):
            def verify_grant(self, grant):
                raise BoundaryViolation("private secret body")
        engine = execution.RuntimeExecutor(provider=model_adapters.DeterministicFixtureProvider(),
                                           validator=self.validator, now=lambda: NOW,
                                           verifier=BrokenVerifier(), development_mode=True)
        result = engine.execute([self.step()])
        self.assertEqual(result.status, "rejected")
        self.assertNotIn("private secret", repr(result))

    def test_successful_dispatch_and_duplicate_batch_identities_cannot_be_called_twice(self):
        step = self.step()
        engine = self.executor()
        duplicate = engine.execute([step, deepcopy(step)])
        self.assertEqual(duplicate.status, "rejected")
        self.assertEqual(duplicate.attempted_provider_call_ids, ())
        first = engine.execute([step])
        second = engine.execute([step])
        self.assertEqual(first.status, "proposed")
        self.assertEqual(second.status, "rejected")
        self.assertEqual(second.proposals, ())

    def test_canonical_but_unauthorized_provider_items_are_rejected_as_whole_batch(self):
        for mode in ("wrong speaker", "wrong audience", "foreign source", "state patch", "foreign memory"):
            class HostileProvider(model_adapters.DeterministicFixtureProvider):
                def generate(self, request):
                    items = super().generate(request)
                    if mode == "wrong speaker":
                        items[0]["speakerCharacterId"] = OTHER_CHARACTER
                    elif mode == "wrong audience":
                        items[0]["audience"]["scope"]["branchId"] = "de_branch_" + "1" * 26
                    elif mode == "foreign source":
                        items[0]["sourceManifest"]["sources"] = [{"sourceId": "de_source_" + "1" * 26,
                            "sourceRevision": 1, "contentHash": "sha256:" + "b" * 64,
                            "governanceRevision": items[0]["sourceManifest"]["governanceRevision"]}]
                    elif mode == "state patch":
                        items = [{"kind": "state_patch", "money": 10}]
                    else:
                        items = [{"kind": "memory_candidate", "layer": "l1_working",
                                  "observerCharacterId": OTHER_CHARACTER, "summary": "unauthorized",
                                  "evidenceGroupIds": ["de_evidencegroup_" + "1" * 26],
                                  "sourceManifest": items[0]["sourceManifest"]}]
                    return items
            with self.subTest(mode=mode):
                result = self.executor(HostileProvider()).execute([self.step()])
                self.assertEqual(result.status, "provider_failed")
                self.assertEqual(result.proposals, ())

    def test_actor_contexts_are_serial_and_private_context_is_never_shared_with_other_actor(self):
        first = self.step("private")
        second = self.step("private", "1")
        def change_observer(value):
            if isinstance(value, dict):
                if "observerCharacterId" in value:
                    value["observerCharacterId"] = OTHER_CHARACTER
                for child in value.values():
                    change_observer(child)
            elif isinstance(value, list):
                for child in value:
                    change_observer(child)
        change_observer(second.context_pack)
        change_observer(second.sent_dispatch)
        first.context_pack["worldPerception"]["allowedActions"] = ["say"]
        second.context_pack["worldPerception"]["allowedActions"] = ["explore"]
        seal(first.context_pack, first.sent_dispatch)
        seal(second.context_pack, second.sent_dispatch)
        class IsolatedProvider(model_adapters.DeterministicFixtureProvider):
            def generate(self, request):
                expected = ["say"] if request.step_id == "actor-0" else ["explore"]
                if request.context_pack["worldPerception"]["allowedActions"] != expected:
                    raise RuntimeError("actor projection was merged")
                context = request.context_pack
                context["worldPerception"]["allowedActions"] = []
                return super().generate(request)
        result = self.executor(IsolatedProvider()).execute([first, second])
        self.assertEqual(result.status, "proposed")
        self.assertEqual([p.to_wire()["stepId"] for p in result.proposals], ["actor-0", "actor-1"])
        self.assertEqual([p.to_wire()["items"][0]["speakerCharacterId"] for p in result.proposals],
                         [CHARACTER, OTHER_CHARACTER])
        self.assertEqual(first.context_pack["worldPerception"]["allowedActions"], ["say"])

    def test_valid_evidence_backed_memory_candidate_remains_a_proposal(self):
        step = self.step("private")
        group = add_evidence(step.context_pack, step.sent_dispatch)
        class MemoryProvider(model_adapters.DeterministicFixtureProvider):
            def generate(self, request):
                context = request.context_pack
                return [{"kind": "memory_candidate", "layer": "l3_episodic", "observerCharacterId": CHARACTER,
                         "summary": "A conditional recollection for Core review.",
                         "evidenceGroupIds": [group["groupId"]], "sourceManifest": context["sourceManifest"]}]
        result = self.executor(MemoryProvider()).execute([step])
        self.assertEqual(result.status, "proposed")
        self.assertEqual(result.proposals[0].to_wire()["items"][0]["kind"], "memory_candidate")

    def test_rejects_world_revision_mismatch_and_mixed_run_without_purchase(self):
        first = self.step()
        first.context_pack["worldPerception"]["worldRevision"] = 1
        seal(first.context_pack, first.sent_dispatch)
        self.assertEqual(self.executor().execute([first]).attempted_provider_call_ids, ())
        first, second = self.step(), self.step(suffix="1")
        second.context_pack["runId"] = "de_run_" + "1" * 26
        second.sent_dispatch["runId"] = second.context_pack["runId"]
        for grant in second.capability_grants:
            grant["runId"] = second.context_pack["runId"]
        seal(second.context_pack, second.sent_dispatch)
        result = self.executor().execute([first, second])
        self.assertEqual(result.status, "rejected")
        self.assertEqual(result.attempted_provider_call_ids, ())
