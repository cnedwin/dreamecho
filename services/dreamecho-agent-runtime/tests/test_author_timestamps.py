"""Exact timestamp equivalence for both AUTHOR protocols."""
import unittest

from dreamecho_agent_runtime.execution.author_runtime import _nanos as runtime_nanos
from dreamecho_agent_runtime.execution.author_capability import _nanos as capability_nanos


class AuthorTimestampTests(unittest.TestCase):
    def test_equivalent_offsets_and_nanoseconds(self):
        examples = {
            "1970-01-01T00:00:00Z": 0,
            "1970-01-01t08:00:00+08:00": 0,
            "1969-12-31T19:00:00-05:00": 0,
            "1969-12-31t23:59:59.999999999z": -1,
            "2026-11-04T01:02:03.123456789+08:00": 1793725323123456789,
        }
        for parse in (runtime_nanos, capability_nanos):
            for value, expected in examples.items():
                with self.subTest(parse=parse.__module__, value=value):
                    self.assertEqual(parse(value), expected)
            for digits in range(1, 10):
                self.assertEqual(parse("1970-01-01T00:00:00." + "1" * digits + "Z"), int(("1" * digits).ljust(9, "0")))

    def test_reject_malformed(self):
        invalid = ("1970-01-01T00:00:00", "1970-02-30T00:00:00Z", "1970-01-01T00:00:00.1234567890Z", "1970-01-01T00:00:00+24:00", "1970-01-01T00:00:00+01:60", "1970-01-01 00:00:00Z", "1970-01-01T00:00:60Z", "1970-01-01T00:00:00.Z", "1970-01-01T00:00:00+0800", "")
        for parse in (runtime_nanos, capability_nanos):
            for value in invalid:
                with self.subTest(parse=parse.__module__, value=value):
                    with self.assertRaises(ValueError):
                        parse(value)


if __name__ == "__main__":
    unittest.main()
