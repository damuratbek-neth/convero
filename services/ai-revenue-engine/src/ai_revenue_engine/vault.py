"""Receipt bytes for one cell. Level 2 stays off until a live key is configured."""

from __future__ import annotations

import hashlib
import os
from dataclasses import dataclass

from cryptography.hazmat.primitives.ciphers.aead import AESGCM


@dataclass
class Envelope:
    algorithm: str
    object_key: str
    dek_wrapped: bytes
    ciphertext: bytes
    sha256_hex: str
    region_id: str


@dataclass
class Signal:
    action: str
    amount_minor: int | None
    phash: str


class MemoryObjects:
    def __init__(self) -> None:
        self.objects: dict[str, bytes] = {}

    def put(self, key: str, body: bytes) -> None:
        if not (key.startswith("us-east/") or key.startswith("eu-central/") or key.startswith("me-central/")):
            raise ValueError("prefix")
        self.objects[key] = body


def seal(kek: bytes, plaintext: bytes, region_id: str, object_id: str) -> Envelope:
    if len(kek) != 32 or region_id not in {"us-east", "eu-central", "me-central"}:
        raise ValueError("vault")
    dek = os.urandom(32)
    wrapped = AESGCM(kek).encrypt(os.urandom(12), dek, None)
    body = AESGCM(dek).encrypt(os.urandom(12), plaintext, None)
    return Envelope(
        algorithm="AES-256-GCM",
        object_key=f"{region_id}/receipts/{object_id}",
        dek_wrapped=wrapped,
        ciphertext=body,
        sha256_hex=hashlib.sha256(body).hexdigest(),
        region_id=region_id,
    )


def phash(image: bytes) -> str:
    return hashlib.sha256(image).hexdigest()


def decide_receipt(
    image: bytes,
    *,
    region_id: str,
    seen: set[str],
    mode: str,
    confirmed_amount: int | None = None,
) -> Signal:
    digest = phash(image)
    if digest in seen:
        return Signal("suppress", None, digest)
    seen.add(digest)
    if mode != "live":
        return Signal("hitl" if confirmed_amount is None else "confirm", confirmed_amount, digest)
    return Signal("measure", None, digest)


def level_two_enabled(mode: str | None = None) -> bool:
    provider = mode if mode is not None else os.environ.get("AI_PROVIDER_MODE", "mock")
    if provider != "live":
        return False
    return bool(os.environ.get("GEMINI_API_KEY")) and bool(os.environ.get("DEEPGRAM_API_KEY"))
