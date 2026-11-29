from copy import deepcopy
from datetime import datetime
from pathlib import Path
import json
import unittest

from dreamecho_agent_runtime.agents.director_method import execute_public_director_method
from dreamecho_agent_runtime.context import CanonicalValidator, canonical_hash
from dreamecho_agent_runtime.execution.serial import RuntimeExecutor
from runtime_fixtures import ROOT


class DirectorMethodTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.validator = CanonicalValidator(ROOT / "contracts/json-schema/dreamecho.schema.json")

    def fixture(self):
        return json.loads((Path(__file__).parent / "fixtures/director-method.json").read_text())

    def test_local_public_method_matches_fixed_structured_proposal_without_supplier(self):
        f = self.fixture()

        class NeverProvider:
            development_only = False
            identity = "must-not-be-called"

            def generate(self, request):
                raise AssertionError("local director crossed supplier boundary")

        executor = RuntimeExecutor(provider=NeverProvider(), validator=self.validator,
                                   now=lambda: datetime.fromisoformat(f["now"].replace("Z", "+00:00")))
        result = executor.execute_director_method(f["publicInput"], f["configuration"])
        self.assertEqual(result.status, "proposed")
        self.assertEqual(result.provider_calls, 0)
        self.assertEqual(result.proposal, f["proposal"])

    def test_model_mode_is_closed_without_creating_a_provider_budget(self):
        f = self.fixture()
        f["configuration"]["method"]["mode"] = "requires_model_dispatch"
        f["publicInput"]["methodVersion"] = canonical_hash(f["configuration"])
        result = execute_public_director_method(self.validator, f["publicInput"], f["configuration"],
                    now=datetime.fromisoformat(f["now"].replace("Z", "+00:00")))
        self.assertEqual(result.status, "closed")
        self.assertEqual(result.error_code, "director_model_dispatch_authorization_required")
        self.assertEqual(result.provider_calls, 0)
        self.assertIsNone(result.proposal)

    def test_private_actor_fields_budget_increase_and_expired_deadline_are_rejected(self):
        original = self.fixture()
        def private(value):
            value["publicInput"]["characters"][0]["hiddenMotives"] = "PRIVATE"
        def budget(value):
            value["publicInput"]["budget"]["providerCalls"] = 1
        def deadline(value):
            value["publicInput"]["budget"]["deadlineAt"] = "2020-01-01T00:00:00Z"
        def scene(value):
            value["publicInput"]["outputAudience"]["sceneId"] = "de_scene_00000000000000000000000099"
        for mutate in [private, budget, deadline, scene]:
            with self.subTest(mutate=mutate.__name__):
                f = deepcopy(original)
                mutate(f)
                result = execute_public_director_method(self.validator, f["publicInput"], f["configuration"],
                    now=datetime.fromisoformat(f["now"].replace("Z", "+00:00")))
                self.assertEqual(result.status, "rejected")
                self.assertIsNone(result.proposal)
                self.assertEqual(result.provider_calls, 0)


if __name__ == "__main__":
    unittest.main()
