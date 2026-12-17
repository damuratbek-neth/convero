from __future__ import annotations

import json
import unittest

from ai_revenue_engine.cascade import WorkspaceState, decide
from ai_revenue_engine.consumer import MemoryConsumer
from ai_revenue_engine.contracts import TOPIC_DISPATCH, Envelope, Signal
from ai_revenue_engine.firewall import strip_phi
from ai_revenue_engine.leakage import estimate, unanswered_high_intent
from ai_revenue_engine.prefilter import amount_in_text, is_payment_trigger
from ai_revenue_engine.router import CircuitOpenError, Router, gemini_flash_lite, refuse_live
from ai_revenue_engine.stt import route_stt
from ai_revenue_engine.vbo import score
from ai_revenue_engine.vision import ContextCache, average_hash, classify_receipt, extract_json


class CascadeTests(unittest.TestCase):
    def test_router_breaker_and_fake(self) -> None:
        def boom(_name: str, _prompt: str, _timeout: float) -> str:
            raise TimeoutError("slow")

        router = Router([gemini_flash_lite(boom)], failures_to_open=2)
        with self.assertRaises(TimeoutError):
            router.complete("a")
        with self.assertRaises(TimeoutError):
            router.complete("b")
        with self.assertRaises(CircuitOpenError):
            router.complete("c")
        self.assertTrue(router._open)

        def ok(name: str, prompt: str, timeout_s: float) -> str:
            self.assertEqual(name, "gemini-flash-lite")
            self.assertGreater(timeout_s, 0)
            return json.dumps({"amount_minor": 5000, "echo": prompt})

        fresh = Router([gemini_flash_lite(ok)])
        self.assertIn("5000", fresh.complete("receipt"))
        with self.assertRaises(RuntimeError):
            refuse_live("openai", "x", 1)

    def test_extract_cache_and_labels(self) -> None:
        cache = ContextCache()
        raw = json.dumps({"amount_minor": 1200, "currency": "BRL"})
        first = extract_json(raw, cache)
        second = extract_json(raw, cache)
        self.assertEqual(first, second)
        self.assertEqual(cache.hits, 1)
        self.assertEqual(classify_receipt("PIX comprovante"), "pix")
        self.assertEqual(classify_receipt("Dubai AED"), "uae")
        self.assertEqual(classify_receipt("Riyadh SAR"), "ksa")
        self.assertEqual(classify_receipt("SWIFT MT103"), "swift")
        self.assertEqual(classify_receipt("Kaspi Gold"), "kaspi")
        self.assertEqual(classify_receipt("Stripe receipt"), "stripe")
        self.assertEqual(len(average_hash(b"\x00\xff" * 8)), 8)

    def test_languages_stt_vbo_leakage(self) -> None:
        self.assertTrue(is_payment_trigger("I paid the invoice"))
        self.assertTrue(is_payment_trigger("paguei o pedido"))
        self.assertTrue(is_payment_trigger("pagué 50 euros"))
        self.assertTrue(is_payment_trigger("دفعت 50 درهم"))
        self.assertTrue(is_payment_trigger("оплатил 5000 сом"))
        self.assertTrue(is_payment_trigger("төлөдүм 5000 сом"))
        self.assertEqual(amount_in_text("total R$ 50,00")[0], "R$")
        self.assertEqual(route_stt("ar-gulf"), "gemini-audio")
        self.assertEqual(route_stt("ru"), "deepgram-nova-3")
        lead = score(0.5, 40, 20)
        if lead is None:
            self.fail("lead")
            return
        self.assertEqual(lead.event_name, "QualifiedLead")
        self.assertEqual(lead.predicted_value, 20)
        self.assertIsNone(score(0.5, 40, 5))
        self.assertTrue(unanswered_high_intent("payment link", 16, False))
        self.assertFalse(unanswered_high_intent("how much is it?", 30, False))
        loss = estimate(4, 1, 2, 25)
        self.assertEqual(loss.replies_per_rep_hour, 4)
        self.assertEqual(loss.lost_usd, 50)

    def test_dispatch_envelope_keeps_region_and_strips_phi(self) -> None:
        state = WorkspaceState()
        decision = decide(
            Signal(
                kind="receipt",
                region_id="eu-central",
                workspace_id="ws",
                amount_minor=5000,
                confidence=0.97,
                phash="h",
                transaction_id="t",
                custom={"diagnosis": "secret", "campaign": "spring"},
            ),
            state,
        )
        self.assertEqual(decision.action, "dispatch")
        self.assertEqual(decision.topic, TOPIC_DISPATCH)
        self.assertEqual(decision.region_id, "eu-central")
        self.assertNotIn("diagnosis", decision.custom)
        self.assertEqual(strip_phi({"phi_note": "x", "campaign": "spring"}), {"campaign": "spring"})
        consumer = MemoryConsumer([Envelope(TOPIC_DISPATCH, "us-east", "ds", "ws")])
        polled = consumer.poll()
        if polled is None:
            self.fail("envelope")
            return
        self.assertTrue(polled.valid())
        self.assertIsNone(consumer.poll())


if __name__ == "__main__":
    unittest.main()
