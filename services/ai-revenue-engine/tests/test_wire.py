from __future__ import annotations

import unittest

from ai_revenue_engine.cascade import WorkspaceState
from ai_revenue_engine.wire import route_payload


def payload(text: str, wamid: str) -> dict[str, object]:
    return {
        "workspace_id": "11111111-1111-1111-1111-111111111111",
        "region_id": "us-east",
        "entry": [
            {
                "changes": [
                    {
                        "value": {
                            "metadata": {"phone_number_id": "15550001111"},
                            "messages": [{"id": wamid, "text": {"body": text}}],
                        }
                    }
                ]
            }
        ],
    }


class WireTests(unittest.TestCase):
    def test_clear_receipt_dispatches(self) -> None:
        envelopes = route_payload(payload("Pix receipt paid $50", "wamid.a"), WorkspaceState(), "mock")
        self.assertEqual(envelopes[0].topic, "revenue.signals.detected")
        self.assertEqual(envelopes[1].topic, "capi.dispatch.queue")
        self.assertEqual(envelopes[1].payload["action"], "dispatch")

    def test_duplicate_phash_is_suppressed(self) -> None:
        state = WorkspaceState()
        route_payload(payload("Pix receipt paid $50", "wamid.a"), state, "mock")
        again = route_payload(payload("Pix receipt paid $50", "wamid.b"), state, "mock")
        self.assertEqual(again[0].payload["action"], "suppress")

    def test_mid_confidence_waits_for_approval(self) -> None:
        envelopes = route_payload(payload("receipt 0.78", "wamid.c"), WorkspaceState(), "mock")
        self.assertEqual(envelopes[0].payload["action"], "hitl")
        self.assertEqual(envelopes[0].payload["confidence"], 0.78)

    def test_future_pay_is_ignored(self) -> None:
        envelopes = route_payload(payload("I will pay next week", "wamid.d"), WorkspaceState(), "mock")
        self.assertEqual(envelopes[0].payload["action"], "ignore")

    def test_live_mode_does_not_invent_a_score(self) -> None:
        envelopes = route_payload(payload("Pix receipt paid $50", "wamid.e"), WorkspaceState(), "live")
        self.assertEqual(envelopes[0].payload["confidence"], 0.0)

    def test_production_refuses_mock_models(self) -> None:
        import os

        from ai_revenue_engine.boot import production_block

        previous = (os.environ.get("APP_ENV"), os.environ.get("AI_PROVIDER_MODE"))
        os.environ["APP_ENV"] = "production"
        os.environ["AI_PROVIDER_MODE"] = "mock"
        try:
            self.assertIn("disabled in production", production_block())
            os.environ["AI_PROVIDER_MODE"] = "live"
            self.assertEqual(production_block(), "")
        finally:
            for name, value in zip(("APP_ENV", "AI_PROVIDER_MODE"), previous, strict=True):
                if value is None:
                    os.environ.pop(name, None)
                else:
                    os.environ[name] = value
