"""Source tests; concentrated execution remains Root-owned and NOT_RUN here."""
import unittest

from dreamecho_agent_runtime.execution.actor_private_planner import validate_selection
from dreamecho_agent_runtime.model_adapters.http_text import _json


class ActorPrivateFiniteSelectionTests(unittest.TestCase):
    def setUp(self):
        self.options=[{"optionId":"de_option_00000000000000000000000000","actionId":"de_action_00000000000000000000000000","targetId":"","publicInstruction":"ACKNOWLEDGE"}]

    def test_exact_finite_candidate(self):
        candidate={"schemaVersion":"1","optionIds":[self.options[0]["optionId"]]}
        self.assertEqual(validate_selection(candidate,self.options),candidate)

    def test_reject_prose_unknown_and_multiple_codes(self):
        for candidate in ["secret",{"schemaVersion":"1","optionIds":[],"thought":"secret"},
                {"schemaVersion":"1","optionIds":["unknown"]},{"schemaVersion":"1","optionIds":[]},
                {"schemaVersion":"1","optionIds":[self.options[0]["optionId"]]*2},
                {"schemaVersion":"1","optionIds":[self.options[0]["optionId"]],"targetId":"other_actor"}]:
            with self.subTest(candidate=candidate),self.assertRaises(ValueError):validate_selection(candidate,self.options)

    def test_duplicate_json_keys_are_rejected(self):
        with self.assertRaises(ValueError):_json(b'{"schemaVersion":"1","schemaVersion":"1","optionIds":[]}')

    def test_provider_cannot_modify_core_options(self):
        options=self.options+self.options
        with self.assertRaises(ValueError):validate_selection({"schemaVersion":"1","optionIds":[self.options[0]["optionId"]]},options)


if __name__=="__main__":unittest.main()
