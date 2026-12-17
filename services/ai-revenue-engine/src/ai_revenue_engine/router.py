"""Model router. Adapters never open a network connection."""

from __future__ import annotations

from collections.abc import Callable
from dataclasses import dataclass, field

Transport = Callable[[str, str, float], str]


class CircuitOpenError(RuntimeError):
    pass


def refuse_live(name: str, _prompt: str, _timeout_s: float) -> str:
    raise RuntimeError(f"live model calls are disabled for {name}")


@dataclass
class Adapter:
    name: str
    transport: Transport

    def complete(self, prompt: str, *, timeout_s: float) -> str:
        return self.transport(self.name, prompt, timeout_s)


def named(name: str, transport: Transport | None = None) -> Adapter:
    return Adapter(name, transport or refuse_live)


def gemini_flash_lite(transport: Transport | None = None) -> Adapter:
    return named("gemini-flash-lite", transport)


def gemini_4_hydrogen(transport: Transport | None = None) -> Adapter:
    return named("gemini-4-hydrogen", transport)


def openai_adapter(transport: Transport | None = None) -> Adapter:
    return named("openai", transport)


def anthropic_adapter(transport: Transport | None = None) -> Adapter:
    return named("anthropic", transport)


def vllm_adapter(transport: Transport | None = None) -> Adapter:
    return named("vllm", transport)


@dataclass
class Router:
    adapters: list[Adapter]
    timeout_s: float = 2.0
    failures_to_open: int = 3
    _failures: int = 0
    _open: bool = False
    calls: list[str] = field(default_factory=list)

    def complete(self, prompt: str) -> str:
        if self._open:
            raise CircuitOpenError("circuit open")
        last: Exception | None = None
        for adapter in self.adapters:
            self.calls.append(adapter.name)
            try:
                text = adapter.complete(prompt, timeout_s=self.timeout_s)
            except TimeoutError as exc:
                self._failures += 1
                if self._failures >= self.failures_to_open:
                    self._open = True
                last = exc
                continue
            self._failures = 0
            return text
        if last is not None:
            raise last
        raise RuntimeError("no adapter")
