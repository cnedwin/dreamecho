"""Authentic Core proof verification; no authorization is inferred from JSON shape."""
import base64
from copy import deepcopy
import hmac
import os
from typing import Any, Mapping, Protocol

import rfc8785


class AuthorizationVerifier(Protocol):
    def verify_grant(self, grant: Mapping[str, Any]) -> bool: ...

    def verify_dispatch(self, dispatch: Mapping[str, Any]) -> bool: ...


class HMACAuthorizationVerifier:
    """Shared service key, at least 256 bits; values and proof bodies are never logged."""

    def __init__(self, key: bytes):
        if not isinstance(key, bytes) or len(key) < 32:
            raise ValueError("hmac_secret_must_be_at_least_32_bytes")
        self._key = bytes(key)

    @classmethod
    def from_environment(cls, environment: Mapping[str, str] | None = None) -> "HMACAuthorizationVerifier":
        environment = os.environ if environment is None else environment
        return cls(environment.get("DREAMECHO_RUNTIME_HMAC_SECRET", "").encode("utf-8"))

    def verify_grant(self, grant: Mapping[str, Any]) -> bool:
        try:
            body = {key: value for key, value in grant.items() if key != "proof"}
            expected = base64.urlsafe_b64encode(hmac.digest(self._key, rfc8785.dumps(body), "sha256"))
            return hmac.compare_digest(expected.rstrip(b"="), grant["proof"].encode("ascii"))
        except (KeyError, ValueError, TypeError, UnicodeError):
            return False

    def verify_dispatch(self, dispatch: Mapping[str, Any]) -> bool:
        try:
            body = deepcopy(dispatch)
            proof = body["sendBoundary"].pop("consumptionProofHash")
            expected = "sha256:" + hmac.digest(self._key, rfc8785.dumps(body), "sha256").hex()
            return hmac.compare_digest(expected.encode("ascii"), proof.encode("ascii"))
        except (KeyError, ValueError, TypeError, UnicodeError):
            return False
