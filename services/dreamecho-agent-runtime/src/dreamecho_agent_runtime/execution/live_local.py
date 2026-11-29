"""Explicit, local-only live supplier assembly. Importing this module starts nothing.

The caller owns secure credential resolution and all Core-side admission. This is
not a production transport and it never creates a quote, permission or dispatch.
"""
from contextlib import contextmanager
from dataclasses import dataclass, field, replace
from threading import Event, Thread
from typing import Callable

from .http_server import RuntimeHTTPConfig, create_server
from dreamecho_agent_runtime.model_adapters.http_text import HttpTextConfig
from .live_local_provider import (
    _LiveLocalSendGate, _LiveLocalDeepSeekProvider, _provider_config_allowed,
    validate_live_local_provider,
)

def create_live_local_server(*, config: RuntimeHTTPConfig, provider_config: HttpTextConfig,
                             resolve_secret: Callable[[str], str], validator,
                             enabled: bool = False, now=None):
    """Create, but do not start, the specifically opted-in loopback listener.

    No environment, secret, proxy, endpoint fallback or model is read here. The
    resolver remains external and is only called for an admitted provider call.
    """
    if (enabled is not True or type(config) is not RuntimeHTTPConfig
            or config.mode != 'development-live-loopback' or config.live_local_enabled
            or config.host not in {'127.0.0.1', '::1'}
            or any((config.tls_cert_file, config.tls_key_file, config.tls_client_ca_file))
            or not _provider_config_allowed(provider_config) or not callable(resolve_secret)):
        raise ValueError('live_local_configuration_invalid')
    gate = _LiveLocalSendGate()
    provider = _LiveLocalDeepSeekProvider(provider_config, send_gate=gate,
                                           resolve_secret=resolve_secret, validator=validator,
                                           **({'now':now} if now is not None else {}))
    server = create_server(config=replace(config, live_local_enabled=True), provider=provider,
                           validator=validator, now=now)
    server.live_local_send_gate = gate
    return server


@dataclass(frozen=True)
class LiveLocalAddress:
    """Only the listener address is exposed; credentials and resolvers are not."""
    host: str
    port: int
    _thread: Thread = field(repr=False, compare=False)

    @property
    def running(self) -> bool:
        """Listener thread only; false does not mean admitted calls finished."""
        return self._thread.is_alive()


@contextmanager
def running_live_local_server(*, config: RuntimeHTTPConfig, provider_config: HttpTextConfig,
                              resolve_secret: Callable[[str], str], validator,
                              enabled: bool = False, now=None):
    """Start an explicitly opted-in listener for the caller's bounded lifetime.

    Exiting closes the send-admission gate and listener. A call that claimed
    admission earlier may still resolve its secret and send after exit, and may
    incur cost. This is not a cancellation, a zero-cost proof or a receipt.
    The caller must preserve original Core dispatch and reconciliation identities.
    """
    server = create_live_local_server(config=config, provider_config=provider_config,
                                      resolve_secret=resolve_secret, validator=validator,
                                      enabled=enabled, now=now)
    started = Event()
    def serve():
        started.set()
        try:
            server.serve_forever(poll_interval=0.05)
        except BaseException:
            # Do not print exception text or credentials from a background thread.
            pass
    thread = Thread(target=serve, name='dreamecho-live-local', daemon=True)
    try:
        thread.start()
        if not started.wait(5) or not thread.is_alive():
            raise RuntimeError('live_local_start_failed')
        yield LiveLocalAddress(host=config.host, port=server.server_port, _thread=thread)
    finally:
        if thread.is_alive():
            server.shutdown()
        server.server_close()
        if thread.ident is not None:
            thread.join(timeout=5)
