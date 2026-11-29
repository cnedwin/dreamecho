import unittest
from pathlib import Path

from dreamecho_agent_runtime.context import CanonicalValidator
from dreamecho_agent_runtime.execution.http_server import RuntimeHTTPConfig, _validate_config
from dreamecho_agent_runtime.execution.image_video_execution import ImageVideoRuntimeBinding, ImageVideoRuntimeHTTPConfig, create_image_video_server
from dreamecho_agent_runtime.model_adapters.image_video_execution import HttpImageVideoConfig, HttpImageVideoProvider


class ImageVideoServerConfigurationTests(unittest.TestCase):
    def provider(self, *, local=True, provider_type=HttpImageVideoProvider, profile="synthetic_image"):
        endpoint = "http://127.0.0.1:1" if local else "https://provider.invalid"
        config = HttpImageVideoConfig(
            provider_identity="http-media:" + "a" * 64,
            generation_endpoint=endpoint + "/generate", poll_endpoint=endpoint + "/poll",
            model="synthetic_image", provider_profile_key=profile,
            credential_reference="env:DREAMECHO_MEDIA_PROVIDER_FIXTURE", capability="ugc_image",
            timeout_seconds=1, development_loopback=local,
        )
        return provider_type(config, resolve_secret=lambda _: "synthetic-secret")

    def config(self, **changes):
        values = dict(mode="development-loopback", host="127.0.0.1", port=0,
                      service_bearer="b" * 32, authorization_hmac_key=b"k" * 32)
        values.update(changes)
        return RuntimeHTTPConfig(**values)

    def test_exact_explicit_loopback_image_provider_is_allowed(self):
        self.assertIsNone(_validate_config(self.config(), self.provider()))

    def test_remote_wildcard_and_subclass_do_not_acquire_fixture_privilege(self):
        class PretendingImageProvider(HttpImageVideoProvider):
            pass

        for config, provider in (
            (self.config(), self.provider(local=False)),
            (self.config(host="0.0.0.0"), self.provider()),
            (self.config(), self.provider(provider_type=PretendingImageProvider)),
        ):
            with self.subTest(host=config.host, provider=type(provider).__name__):
                with self.assertRaises(ValueError):
                    _validate_config(config, provider)

    def test_image_provider_does_not_bypass_production_tls(self):
        with self.assertRaises(ValueError):
            _validate_config(self.config(mode="production"), self.provider())

    def test_every_image_binding_requires_explicit_loopback(self):
        validator = CanonicalValidator(Path(__file__).resolve().parents[3] / "contracts/json-schema/dreamecho.schema.json")
        config = ImageVideoRuntimeHTTPConfig(host="127.0.0.1", port=0, mode="development-loopback",
                                            service_bearer="b" * 32, authorization_hmac_key=b"k" * 32)

        def binding(profile, local):
            return ImageVideoRuntimeBinding(
                provider=self.provider(profile=profile, local=local),
                configuration_hash="sha256:" + "a" * 64, physical_binding_hash="sha256:" + "b" * 64,
                deployment_id="de_deployment_" + "0" * 26, deployment_revision=1, region="local",
            )

        for reverse in (False, True):
            pairs = [("local_image", binding("local_image", True)), ("remote_image", binding("remote_image", False))]
            if reverse:
                pairs.reverse()
            with self.subTest(remote_first=reverse):
                with self.assertRaises(ValueError):
                    create_image_video_server(config=config, bindings=dict(pairs), validator=validator)

        server = create_image_video_server(config=config, bindings={"first": binding("first", True), "second": binding("second", True)}, validator=validator)
        server.server_close()
