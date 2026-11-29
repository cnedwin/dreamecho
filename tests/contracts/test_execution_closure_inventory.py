"""Cross-owner historical projection must preserve unregistered changes."""
from tests.contracts.historical_stages import stage_document
from copy import deepcopy
import hashlib
import json
from pathlib import Path
import unittest

import rfc8785
from tests.contracts.content_transfer_inventory import restore_pre_content_transfer_definitions
from tests.contracts.character_profile_v4_inventory import restore_pre_character_profile_v4_definitions,restore_pre_character_profile_v4_examples
from tests.contracts.author_business_closure_inventory import (
    AUTHOR_BUSINESS_CLOSURE_NAMES,
    restore_pre_author_business_closure_definitions,
)
from tests.contracts.execution_closure_inventory import (
    BUSINESS_CLOSURE_EXAMPLES,
    restore_pre_execution_closure_definitions,
    restore_pre_execution_closure_examples,
)
from tests.contracts.player_text_budget_inventory import (
    PLAYER_TEXT_BUDGET_DEFS,
    restore_pre_player_text_budget_definitions,
)

ROOT = Path(__file__).resolve().parents[2]
BASELINE = '41ba796766f8d54f341127ace486f57cbb86b441ea4aba3b5bef79e81dd0263b'


class ExecutionClosureInventoryContracts(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.definitions = stage_document('856', 'schema')['$defs']

    def test_exact_registered_inverses_commute_and_preserve_both_owner_inputs(self):
        source = deepcopy(self.definitions)
        a_then_b = restore_pre_author_business_closure_definitions(
            restore_pre_player_text_budget_definitions(source))
        b_then_a = restore_pre_player_text_budget_definitions(
            restore_pre_author_business_closure_definitions(source))
        self.assertEqual(a_then_b, b_then_a)
        self.assertEqual(restore_pre_execution_closure_definitions(source), a_then_b)
        self.assertEqual(restore_pre_execution_closure_definitions(a_then_b), a_then_b)
        self.assertEqual(len(a_then_b), 843)
        self.assertEqual(hashlib.sha256(rfc8785.dumps(a_then_b)).hexdigest(), BASELINE)
        self.assertEqual(source, self.definitions)

    def test_partial_or_changed_registered_inventory_cannot_disappear(self):
        for name in sorted(AUTHOR_BUSINESS_CLOSURE_NAMES | PLAYER_TEXT_BUDGET_DEFS):
            with self.subTest(definition=name):
                changed = deepcopy(self.definitions)
                del changed[name]
                with self.assertRaises(AssertionError):
                    restore_pre_execution_closure_definitions(changed)
                changed = deepcopy(self.definitions)
                changed[name]['x-unregistered-change'] = True
                with self.assertRaises(AssertionError):
                    restore_pre_execution_closure_definitions(changed)

    def test_old_definition_and_unregistered_sibling_survive_composition(self):
        changed = deepcopy(self.definitions)
        changed['UnregisteredExecutionSentinelV1'] = {'type': 'string', 'const': 'keep'}
        changed['CreateTurnRequest']['additionalProperties'] = True
        restored = restore_pre_execution_closure_definitions(changed)
        self.assertEqual(restored['UnregisteredExecutionSentinelV1'], changed['UnregisteredExecutionSentinelV1'])
        self.assertTrue(restored['CreateTurnRequest']['additionalProperties'])
        self.assertNotEqual(hashlib.sha256(rfc8785.dumps(restored)).hexdigest(), BASELINE)

    def test_three_exact_example_records_are_removed_without_hiding_other_cases(self):
        cases = restore_pre_character_profile_v4_examples(stage_document('856', 'examples')['cases'])
        for case in BUSINESS_CLOSURE_EXAMPLES:
            self.assertEqual(cases.count(case), 1)
        old = restore_pre_execution_closure_examples(cases)
        self.assertEqual(len(old), len(cases) - 3)
        self.assertEqual(restore_pre_execution_closure_examples(old), old)
        sentinel = {**BUSINESS_CLOSURE_EXAMPLES[0], 'name': 'unregistered_same_schema'}
        self.assertEqual(restore_pre_execution_closure_examples(cases + [sentinel]), old + [sentinel])
        for kind in ('partial', 'duplicate', 'edited'):
            changed = deepcopy(cases)
            selected = changed.index(BUSINESS_CLOSURE_EXAMPLES[0])
            if kind == 'partial':
                del changed[selected]
            elif kind == 'duplicate':
                changed.append(deepcopy(changed[selected]))
            else:
                changed[selected]['valid'] = False
            with self.subTest(kind=kind), self.assertRaises(AssertionError):
                restore_pre_execution_closure_examples(changed)
