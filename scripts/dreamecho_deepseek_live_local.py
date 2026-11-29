"""Explicit local test assembly; import alone starts nothing and reads no secret.

The caller supplies Core admission credentials and owns the bounded lifetime.
An admitted call can incur cost, including after shutdown if already in flight.
"""
from contextlib import contextmanager

from scripts.dreamecho_deepseek_credential import CREDENTIAL_REFERENCE, resolve_secret
from dreamecho_agent_runtime.execution.live_local import running_live_local_server
from dreamecho_agent_runtime.model_adapters.http_text import HttpTextConfig


@contextmanager
def running_deepseek_local(*, config, provider_config, validator, enabled=False, now=None):
    """Run only the fixed credential reference under the live-local safety gates."""
    if (enabled is not True or type(provider_config) is not HttpTextConfig
            or provider_config.credential_reference != CREDENTIAL_REFERENCE):
        raise ValueError('deepseek_local_configuration_invalid')
    with running_live_local_server(config=config, provider_config=provider_config,
                                   resolve_secret=resolve_secret, validator=validator,
                                   enabled=True, now=now) as address:
        yield address
