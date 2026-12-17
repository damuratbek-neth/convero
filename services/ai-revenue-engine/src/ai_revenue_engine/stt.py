"""Speech routing. Gulf Arabic uses Gemini audio. Other languages use Deepgram Nova-3."""

from __future__ import annotations

_GULF = frozenset({"ar-gulf", "ar-ae", "ar-sa", "gulf-arabic"})


def route_stt(language: str) -> str:
    if language.replace("_", "-").casefold() in _GULF:
        return "gemini-audio"
    return "deepgram-nova-3"
