from __future__ import annotations

import unittest

from behavior import run_behavior


class GoldenBehaviorTests(unittest.TestCase):
    def test_thresholds(self) -> None:
        stats = run_behavior()
        self.assertGreater(stats["cases"], 22)
        self.assertGreaterEqual(stats["precision"], 0.985)
        self.assertEqual(stats["duplicate_dispatches"], 0)
        self.assertEqual(stats["future_intent_false_positives"], 0)
        self.assertEqual(stats["phi_leaks"], 0)


if __name__ == "__main__":
    unittest.main()
