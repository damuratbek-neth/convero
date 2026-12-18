import json
import tempfile
import unittest
from pathlib import Path

from harness import MINIMUM, evaluate, render, run


class HarnessTests(unittest.TestCase):
    def test_small_set_does_not_claim_partner_accuracy(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "few.json"
            path.write_text(json.dumps([{"phash": "a", "dispatched": True}]))
            code, text = run(path, live=True)
        self.assertEqual(code, 2)
        self.assertIn("sample_count 1", text)
        self.assertIn("error_count 0", text)
        self.assertIn("each event is reconciled with you", text)
        self.assertNotIn("%", text)
        self.assertNotIn("partner receipt accuracy", text)

    def test_phi_and_duplicate_fail_and_a_full_set_prints_both_numbers(self) -> None:
        phi = [{"phash": "p", "dispatched": True, "custom": {"diagnosis": "secret"}}]
        self.assertEqual(evaluate(phi).error_count, 1)
        self.assertIsNone(evaluate(phi).partner_accuracy)
        duplicate = [
            {"phash": "same", "dispatched": True},
            {"phash": "same", "dispatched": True},
        ]
        self.assertEqual(evaluate(duplicate).error_count, 1)
        samples = [{"phash": f"h{i}", "dispatched": True, "custom": {"campaign": "spring"}} for i in range(MINIMUM)]
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "full.json"
            path.write_text(json.dumps(samples))
            code, text = run(path, live=False)
        self.assertEqual(code, 0)
        self.assertIn(f"sample_count {MINIMUM}", text)
        self.assertIn("error_count 0", text)
        self.assertIn("not partner receipt accuracy", render(evaluate(samples), live=True))


if __name__ == "__main__":
    unittest.main()
