"""Explicit, disabled-by-default AUTHOR follow-on Runtime process.

Each configured process serves one immutable physical/model binding. Core's
registered endpoint registry chooses that binding before consuming the grant.
No business database, route choice, funding or retry is available in this host.
"""
import base64
import os
from pathlib import Path
import re

from dreamecho_agent_runtime.context import BoundaryViolation, CanonicalValidator
from dreamecho_agent_runtime.model_adapters.http_text import HttpTextConfig, _json
from .author_capability import AuthorCapabilityHTTPConfig, AuthorCapabilityHttpTextProvider, create_author_capability_server


def load_author_capability_runtime(environment, validator):
    if environment.get("DREAMECHO_AUTHOR_CAPABILITY_RUNTIME_ENABLED") != "1":
        raise ValueError("author_capability_runtime_unavailable")
    path = Path(environment.get("DREAMECHO_AUTHOR_CAPABILITY_RUNTIME_CONFIG", ""))
    if not path.is_absolute():
        raise ValueError("author_capability_runtime_configuration_invalid")
    with path.open("rb") as source:
        raw = source.read(65537)
    if len(raw) > 65536:
        raise ValueError("author_capability_runtime_configuration_invalid")
    config = _json(raw)
    validator.validate("AuthorCapabilityRuntimeDeploymentV2", config)
    encoded = environment.get("DREAMECHO_AUTHOR_CAPABILITY_SIGNING_KEY_BASE64", "")
    if not re.fullmatch(r"[A-Za-z0-9+/]{43,86}", encoded):
        raise ValueError("author_capability_runtime_configuration_invalid")
    key = base64.b64decode(encoded + "=" * (-len(encoded) % 4), validate=True)
    if base64.b64encode(key).decode().rstrip("=") != encoded or not 32 <= len(key) <= 64:
        raise ValueError("author_capability_runtime_configuration_invalid")

    def secret(reference):
        if not re.fullmatch(r"env:DREAMECHO_AUTHOR_CAPABILITY_PROVIDER_[A-Z0-9_]{1,96}", reference):
            raise ValueError("author_capability_provider_credential_unavailable")
        value = environment.get(reference[4:], "")
        if not value or len(value) > 4096 or "\r" in value or "\n" in value:
            raise ValueError("author_capability_provider_credential_unavailable")
        return value

    provider = AuthorCapabilityHttpTextProvider(HttpTextConfig(**config["provider"]), resolve_secret=secret, validator=validator)
    http = AuthorCapabilityHTTPConfig(**config["http"],
        service_bearer=environment.get("DREAMECHO_AUTHOR_CAPABILITY_SERVICE_BEARER", ""), authorization_hmac_key=key)
    return create_author_capability_server(config=http, provider=provider, validator=validator,
        configuration_hash=config["configurationHash"], recipe_key=config["recipeKey"],
        recipe_version=config["recipeVersion"], binding=config["binding"])


def main():
    try:
        schema = Path(__file__).resolve().parents[5] / "contracts/json-schema/dreamecho.schema.json"
        server = load_author_capability_runtime(os.environ, CanonicalValidator(schema))
    except (ValueError, TypeError, KeyError, OSError, BoundaryViolation):
        print("DreamEcho AUTHOR Runtime unavailable: complete independent configuration required.", flush=True)
        return 2
    print("DreamEcho AUTHOR Runtime listening with an explicit provider binding.", flush=True)
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        server.server_close()
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
