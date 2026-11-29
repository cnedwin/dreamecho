"""Local supplier admission policy, independent of HTTP listener assembly.

Both the server boundary and explicit assembly share these exact types and
checks. Importing this module neither opens a listener nor resolves a secret.
"""
from threading import Lock

from dreamecho_agent_runtime.model_adapters.http_text import HttpTextConfig, HTTPProviderFailure, _hash
from dreamecho_agent_runtime.model_adapters.deepseek_text import DeepSeekHttpTextProvider

_DEEPSEEK_ENDPOINT = 'https://api.deepseek.com/chat/completions'
_DEEPSEEK_MODEL = 'deepseek-flash'


class _LiveLocalSendGate:
    """Linearizes shutdown against admission to the provider-call boundary."""
    def __init__(self):
        self._lock = Lock()
        self._open = True

    def claim(self) -> bool:
        with self._lock:
            return self._open

    def close(self) -> None:
        with self._lock:
            self._open = False


class _LiveLocalDeepSeekProvider(DeepSeekHttpTextProvider):
    def __init__(self, config, *, send_gate, **kwargs):
        self._send_gate = send_gate
        super().__init__(config, **kwargs)

    def _call(self, request, body, context, manifest, end, cancelled):
        # This is the irreversible admission boundary: after claim, a call is
        # in flight even if socket I/O has not happened yet. The lock never
        # spans secret resolution, DNS, TLS, network I/O or result handling.
        if not self._send_gate.claim():
            self._observe(request.provider_call_id, 'not_sent')
            self._transport(request, {'state':'not_sent','reason':'configuration_unavailable',
                                      'providerRequestHash':_hash(body)})
            raise HTTPProviderFailure('not_sent')
        return super()._call(request, body, context, manifest, end, cancelled)


def _provider_config_allowed(config: HttpTextConfig) -> bool:
    return (type(config) is HttpTextConfig and config.endpoint == _DEEPSEEK_ENDPOINT
            and config.model == _DEEPSEEK_MODEL and config.development_loopback is False)


def validate_live_local_provider(provider) -> bool:
    """Only the exact locked profile can enter this development listener."""
    return (type(provider) is _LiveLocalDeepSeekProvider
            and _provider_config_allowed(provider.config)
            and provider.development_only is False
            and getattr(provider, '_url', None) is not None
            and provider._url.geturl() == _DEEPSEEK_ENDPOINT)


