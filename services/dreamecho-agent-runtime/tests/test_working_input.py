"""Working input stays separate from committed context, but binds every execution source."""
from copy import deepcopy
import hashlib
import json
import unittest

import rfc8785

from dreamecho_agent_runtime import execution, model_adapters
from dreamecho_agent_runtime.context import CanonicalValidator, request_hash
from runtime_fixtures import ROOT, NOW, OTHER_CHARACTER, ExplicitTestVerifier, fixture, add_evidence


def jcs_hash(value):
    return "sha256:" + hashlib.sha256(rfc8785.dumps(value)).hexdigest()


def working_step(kind="public", suffix="0", with_evidence=False):
    unittest.TestCase().assertIn("current_working_intent", execution.ActorStep.__dataclass_fields__,
                                 "Runtime needs a separate current working input boundary")
    context, grants, dispatch = fixture(kind, suffix)
    if with_evidence:
        add_evidence(context, dispatch)
    intent = {"type": "say", "text": "Current player input, not a committed world fact."}
    working = {"turnId": context["turnId"], "intent": intent,
               "readScope": deepcopy(context["readScope"]),
               "outputAudience": deepcopy(context["outputAudience"]),
               "source": {"sourceId": "de_source_" + "2" * 26, "sourceRevision": 1,
                          "contentHash": jcs_hash(intent),
                          "governanceRevision": deepcopy(context["governanceRevision"])}}
    manifest = {"sources": sorted(context["sourceManifest"]["sources"] + [working["source"]],
                                  key=lambda source: source["sourceId"]),
                "governanceRevision": deepcopy(context["governanceRevision"])}
    manifest["manifestHash"] = jcs_hash(manifest)
    dispatch["sourceManifest"] = deepcopy(manifest)
    for grant in grants:
        grant["sourceVersion"] = manifest["manifestHash"]
    reseal(context, working, manifest, dispatch)
    return execution.ActorStep(context_pack=context, capability_grants=grants, sent_dispatch=dispatch,
                               expected_world_revision=0, current_working_intent=working,
                               execution_source_manifest=manifest)


def reseal(context, working, manifest, dispatch):
    omitted = {"requestHash", "status", "authorizedAt", "expiresAt", "sendBoundary"}
    dispatch["requestHash"] = jcs_hash({"contextPack": context, "currentWorkingIntent": working,
        "executionSourceManifest": manifest,
        "dispatch": {k: v for k, v in dispatch.items() if k not in omitted}})


class WorkingInputTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.validator = CanonicalValidator(ROOT / "contracts/json-schema/dreamecho.schema.json")

    def engine(self, provider=None):
        return execution.RuntimeExecutor(provider=provider or model_adapters.DeterministicFixtureProvider(),
            validator=self.validator, now=lambda: NOW, verifier=ExplicitTestVerifier(), development_mode=True)

    def test_explicit_working_input_reaches_provider_separately_and_proposal_binds_full_closure(self):
        step = working_step(with_evidence=True)
        original_context = deepcopy(step.context_pack)
        class InputProvider(model_adapters.DeterministicFixtureProvider):
            def generate(self, request):
                if json.loads(request.working_intent_json) != step.current_working_intent:
                    raise AssertionError("working input omitted")
                if request.context_pack != original_context:
                    raise AssertionError("committed context was changed")
                return super().generate(request)
        result = self.engine(InputProvider()).execute([step])
        self.assertEqual(result.status, "proposed")
        proposal = result.proposals[0].to_wire()
        self.assertEqual(proposal["sourceManifest"], step.execution_source_manifest)
        self.assertEqual(proposal["items"][0]["sourceManifest"], step.execution_source_manifest)
        self.assertEqual(step.context_pack, original_context)
        self.assertEqual(len(original_context["sourceManifest"]["sources"]), 1)
        self.assertEqual(len(proposal["sourceManifest"]["sources"]), 2)
        self.assertEqual(request_hash(step.context_pack, step.sent_dispatch,
            step.current_working_intent, step.execution_source_manifest), step.sent_dispatch["requestHash"])

    def test_tampered_input_and_forged_source_hash_are_rejected_before_generation(self):
        for mode in ("unsealed input", "forged source", "turn", "scope", "permission", "audience", "source governance"):
            step = working_step()
            working = step.current_working_intent
            if mode in {"unsealed input", "forged source"}:
                working["intent"]["text"] = "tampered private input"
            elif mode == "turn":
                working["turnId"] = "de_turn_" + "1" * 26
            elif mode == "scope":
                working["readScope"]["scope"]["branchId"] = "de_branch_" + "1" * 26
            elif mode == "permission":
                working["readScope"]["permissions"].append("private_body.read")
            elif mode == "source governance":
                working["source"]["governanceRevision"]["deletionEpoch"] = 1
            else:
                working["outputAudience"]["participantCharacterIds"].append(OTHER_CHARACTER)
            if mode != "unsealed input":
                reseal(step.context_pack, working, step.execution_source_manifest, step.sent_dispatch)
            with self.subTest(mode=mode):
                result = self.engine().execute([step])
                self.assertEqual(result.status, "rejected")
                self.assertEqual(result.proposals, ())
                self.assertEqual(result.attempted_provider_call_ids, ())

    def test_execution_manifest_rejects_erased_extra_or_conflicting_source_closure(self):
        for mode in ("erased", "orphan", "conflict", "hash", "grant", "dispatch"):
            step = working_step(with_evidence=True)
            manifest = step.execution_source_manifest
            if mode == "erased":
                manifest["sources"] = manifest["sources"][:1]
            elif mode == "orphan":
                orphan = deepcopy(manifest["sources"][0])
                orphan["sourceId"] = "de_source_" + "3" * 26
                manifest["sources"].append(orphan)
            elif mode == "conflict":
                duplicate = deepcopy(manifest["sources"][0])
                duplicate["sourceRevision"] += 1
                manifest["sources"].append(duplicate)
            elif mode == "hash":
                manifest["manifestHash"] = "sha256:" + "b" * 64
            elif mode == "grant":
                step.capability_grants[0]["sourceVersion"] = step.context_pack["sourceManifest"]["manifestHash"]
            else:
                step.sent_dispatch["sourceManifest"] = deepcopy(step.context_pack["sourceManifest"])
            if mode not in {"hash", "grant", "dispatch"}:
                manifest["manifestHash"] = jcs_hash({k: v for k, v in manifest.items() if k != "manifestHash"})
                step.sent_dispatch["sourceManifest"] = deepcopy(manifest)
                for grant in step.capability_grants:
                    grant["sourceVersion"] = manifest["manifestHash"]
            reseal(step.context_pack, step.current_working_intent, manifest, step.sent_dispatch)
            with self.subTest(mode=mode):
                result = self.engine().execute([step])
                self.assertEqual(result.status, "rejected")
                self.assertEqual(result.attempted_provider_call_ids, ())

    def test_private_working_input_cannot_be_reused_by_public_or_other_observer_context(self):
        private = working_step("private")
        for kind in ("public", "director", "private"):
            target = working_step(kind)
            target.current_working_intent.update(deepcopy(private.current_working_intent))
            if kind == "private":
                target.current_working_intent["readScope"]["observerCharacterId"] = OTHER_CHARACTER
                target.current_working_intent["outputAudience"]["observerCharacterId"] = OTHER_CHARACTER
            reseal(target.context_pack, target.current_working_intent,
                   target.execution_source_manifest, target.sent_dispatch)
            with self.subTest(kind=kind):
                self.assertEqual(self.engine().execute([target]).status, "rejected")

    def test_unknown_or_partial_batch_never_returns_candidates(self):
        for unknown in (False, True):
            class FailingProvider(model_adapters.DeterministicFixtureProvider):
                def generate(self, request):
                    if request.step_id == "actor-1":
                        if unknown:
                            raise TimeoutError("private input")
                        raise model_adapters.ProviderFailure("private input")
                    return super().generate(request)
            result = self.engine(FailingProvider()).execute([working_step(), working_step(suffix="1")])
            self.assertEqual(result.status, "provider_unknown" if unknown else "provider_failed")
            self.assertEqual(result.proposals, ())
            self.assertEqual(len(result.attempted_provider_call_ids), 2)


if __name__ == "__main__":
    unittest.main()
