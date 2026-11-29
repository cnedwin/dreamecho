"""Explicit separate visual Runtime entry point; disabled without full config.

Run with python -m dreamecho_agent_runtime.execution.image_video_execution_main.
This module never creates a DB connection, authorizes spending, downloads tools,
follows provider URLs, or reuses a World/voice runtime HMAC key.
"""
import base64
import os
from pathlib import Path
import re

from dreamecho_agent_runtime.context import BoundaryViolation, CanonicalValidator
from dreamecho_agent_runtime.model_adapters.http_text import _json
from dreamecho_agent_runtime.model_adapters.image_video_execution import HttpImageVideoConfig, HttpImageVideoProvider
from .image_video_execution import ImageVideoRuntimeBinding, ImageVideoRuntimeHTTPConfig, create_image_video_server


def load_image_video_runtime(environment, validator):
    if environment.get("DREAMECHO_IMAGE_VIDEO_RUNTIME_ENABLED") != "1":
        raise ValueError("image_video_runtime_unavailable")
    path = Path(environment.get("DREAMECHO_IMAGE_VIDEO_RUNTIME_CONFIG", ""))
    if not path.is_absolute(): raise ValueError("image_video_runtime_configuration_invalid")
    with path.open("rb") as source:
        raw = source.read(131073)
    if len(raw) > 131072: raise ValueError("image_video_runtime_configuration_invalid")
    config = _json(raw)
    validator.validate("ImageVideoRuntimeDeploymentV2", config)
    encoded = environment.get("DREAMECHO_IMAGE_VIDEO_SIGNING_KEY_BASE64", "")
    if not re.fullmatch(r"[A-Za-z0-9+/]{43,86}", encoded):
        raise ValueError("image_video_runtime_configuration_invalid")
    key = base64.b64decode(encoded + "=" * (-len(encoded) % 4), validate=True)
    if base64.b64encode(key).decode().rstrip("=") != encoded or not 32 <= len(key) <= 64:
        raise ValueError("image_video_runtime_configuration_invalid")
    def secret(reference):
        if not re.fullmatch(r"env:DREAMECHO_MEDIA_PROVIDER_[A-Z0-9_]{1,96}", reference):
            raise ValueError("image_video_provider_credential_unavailable")
        value = environment.get(reference[4:], "")
        if not value or len(value) > 4096 or "\r" in value or "\n" in value:
            raise ValueError("image_video_provider_credential_unavailable")
        return value
    providers = {}
    for row in config["bindings"]:
        provider = HttpImageVideoProvider(HttpImageVideoConfig(**row["provider"]), resolve_secret=secret)
        profile = provider.config.provider_profile_key
        if profile in providers: raise ValueError("image_video_runtime_duplicate_profile")
        providers[profile] = ImageVideoRuntimeBinding(provider=provider, **row["binding"])
    http = ImageVideoRuntimeHTTPConfig(**config["http"],
        service_bearer=environment.get("DREAMECHO_IMAGE_VIDEO_SERVICE_BEARER", ""), authorization_hmac_key=key)
    return create_image_video_server(config=http, bindings=providers, validator=validator)


def main():
    try:
        schema = Path(__file__).resolve().parents[5] / "contracts/json-schema/dreamecho.schema.json"
        server = load_image_video_runtime(os.environ, CanonicalValidator(schema))
    except (ValueError, TypeError, KeyError, OSError, BoundaryViolation):
        print("DreamEcho visual Runtime unavailable: complete independent service configuration required.", flush=True)
        return 2
    print("DreamEcho visual Runtime listening with explicit provider bindings.", flush=True)
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        server.server_close()
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
