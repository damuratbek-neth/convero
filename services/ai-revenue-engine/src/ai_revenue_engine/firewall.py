"""Health-safe strip. PHI does not ride in CAPI custom parameters."""

from __future__ import annotations

PHI_KEYS = frozenset(
    {
        "diagnosis",
        "medication",
        "ssn",
        "dob",
        "mrn",
        "patient",
        "phi",
        "ctwa_clid",
        "fbp",
        "fbc",
        "client_ip_address",
        "client_user_agent",
        "ig_sid",
        "page_scoped_user_id",
    }
)


def strip_phi(custom: dict[str, str]) -> dict[str, str]:
    kept: dict[str, str] = {}
    for key, value in custom.items():
        lowered = key.lower()
        if lowered in PHI_KEYS or lowered.startswith("phi_"):
            continue
        kept[key] = value
    return kept


def phi_leaked(custom: dict[str, str]) -> bool:
    for key in custom:
        lowered = key.lower()
        if lowered in PHI_KEYS or lowered.startswith("phi_"):
            return True
    return False
