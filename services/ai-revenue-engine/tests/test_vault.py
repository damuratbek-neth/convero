import unittest

from ai_revenue_engine.vault import MemoryObjects, decide_receipt, level_two_enabled, seal


class VaultTests(unittest.TestCase):
    def test_receipt_envelope_hides_plaintext(self) -> None:
        kek = b"k" * 32
        image = b"\xff\xd8\xffjpeg-receipt"
        envelope = seal(kek, image, "us-east", "one")
        store = MemoryObjects()
        store.put(envelope.object_key, image)
        self.assertTrue(envelope.object_key.startswith("us-east/receipts/"))
        self.assertEqual(envelope.algorithm, "AES-256-GCM")
        self.assertNotIn(image, envelope.ciphertext)
        self.assertNotIn(image, envelope.dek_wrapped)

    def test_repeat_phash_does_not_dispatch_again(self) -> None:
        seen: set[str] = set()
        image = b"same-jpeg"
        first = decide_receipt(image, region_id="us-east", seen=seen, mode="mock")
        second = decide_receipt(image, region_id="us-east", seen=seen, mode="mock")
        self.assertEqual(first.action, "hitl")
        self.assertEqual(second.action, "suppress")

    def test_missing_gemini_key_does_not_invent_an_amount(self) -> None:
        self.assertFalse(level_two_enabled("mock"))
        signal = decide_receipt(b"jpeg", region_id="us-east", seen=set(), mode="mock")
        self.assertIsNone(signal.amount_minor)
        confirmed = decide_receipt(b"other", region_id="us-east", seen=set(), mode="mock", confirmed_amount=5000)
        self.assertEqual(confirmed.amount_minor, 5000)


if __name__ == "__main__":
    unittest.main()
