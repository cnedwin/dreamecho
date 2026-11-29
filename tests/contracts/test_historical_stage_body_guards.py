import copy
import hashlib
import json
from pathlib import Path
import unittest
import rfc8785
from tests.contracts import player_performance_turn_inventory as player
from tests.contracts import generation_adoption_inventory as adoption

ROOT = Path(__file__).resolve().parents[2]

def snapshot(path, expected):
    data = (ROOT / path).read_bytes()
    if hashlib.sha256(data).hexdigest() != expected:
        raise AssertionError('historical source bytes changed')
    return json.loads(data)['$defs']

class HistoricalStageBodyGuards(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.player = snapshot('tests/contracts/fixtures/historical/player-turn-v1.schema.json', 'fecc72d2d57002d2010677e0451cd38d52a0181a58ad597e67f3dde0565bd011')
        cls.adoption = snapshot('tests/contracts/fixtures/historical/generation-adoption-v1.schema.json', 'a11571cd9dd9ed0c4540d614c8d5ba9adcc4546dd717b885ddbd8dcfb3660dac')

    def test_snapshot_replay_immutability_and_unknown_preservation(self):
        for source, inverse, expected in ((self.player, player.restore_pre_player_turn_exact_stage, '555565502cbde3a0a08331c8b2b689618997aeb5a98e0ff298f1392570ab3ff9'), (self.adoption, adoption.without_generation_adoption_exact_stage, '10ee306a1a8f673c47d054e320d488e232f176c8aa59d28416029e85d4d84959')):
            with self.subTest(inverse=inverse.__name__):
                original = copy.deepcopy(source)
                result = inverse(source)
                self.assertEqual(hashlib.sha256(rfc8785.dumps(result)).hexdigest(), expected)
                self.assertEqual(source, original)
                extra = copy.deepcopy(source); extra['UnregisteredSentinel'] = {'const': 'keep'}
                self.assertEqual(inverse(extra)['UnregisteredSentinel'], {'const': 'keep'})
                self.assertIn('UnregisteredSentinel', extra)

    def test_each_registered_body_mutation_and_missing_rejected(self):
        for source, names, inverse in ((self.player, player.PLAYER_TURN_DEFS, player.restore_pre_player_turn_exact_stage), (self.adoption, adoption.GENERATION_ADOPTION_DEFS, adoption.without_generation_adoption_exact_stage)):
            for name in names:
                for mode in ('mutated', 'missing'):
                    with self.subTest(name=name, mode=mode):
                        changed = copy.deepcopy(source)
                        if mode == 'mutated': changed[name]['unapprovedMutation'] = True
                        else: del changed[name]
                        original = copy.deepcopy(changed)
                        with self.assertRaises(AssertionError): inverse(changed)
                        self.assertEqual(changed, original)
