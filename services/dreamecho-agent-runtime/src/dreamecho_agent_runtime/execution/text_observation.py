"""Closed negotiated transport candidates; no price, finality or write authority."""
from copy import deepcopy
from typing import Any, Sequence

from dreamecho_agent_runtime.context import BoundaryViolation, CanonicalValidator
from .serial import ActorStep

TEXT_RESULT_HEADER = "X-DreamEcho-Runtime-Result"
TEXT_RESULT_VERSION = "text-observation-v1"
TEXT_RESULT_MAX_BYTES = 1048576


def wire_text_result(result: dict[str, Any], steps: Sequence[ActorStep], provider,
                     validator: CanonicalValidator, snapshots: Sequence[dict[str, Any] | None]) -> dict[str, Any]:
    """Bind only calls actually attempted after Runtime's signed-envelope checks.

    Never accept observation identity fields from provider JSON. This projection
    remains a candidate for Core to match against its durable one-shot dispatch.
    """
    attempted = result["attemptedProviderCallIds"]
    dispatches = [s.sent_dispatch for s in steps]
    expected = [d["providerCallId"] for d in dispatches]
    if (not provider.text_observation_supported or len(attempted) > 4
            or len(set(attempted)) != len(attempted) or attempted != expected[:len(attempted)] or len(snapshots) != len(attempted)):
        raise BoundaryViolation("runtime_text_binding_invalid")
    observations = []
    for dispatch, transport in zip(dispatches, snapshots):
        if dispatch["providerIdentity"] != provider.identity:
            raise BoundaryViolation("runtime_text_binding_invalid")
        if transport is None:
            raise BoundaryViolation("runtime_text_binding_invalid")
        observations.append({"schemaVersion": "1", "providerIdentity": dispatch["providerIdentity"],
            "providerCallId": dispatch["providerCallId"], "dispatchAuthorizationId": dispatch["dispatchAuthorizationId"],
            "runtimeRequestHash": dispatch["requestHash"], "executionFence": dispatch["executionFence"],
            "authorityGeneration": dispatch["authorityGeneration"], "transport": deepcopy(transport)})
    value = {"schemaVersion": "1", "result": deepcopy(result), "observations": observations}
    validator.validate("RuntimeTextExecutionResultV1", value)
    return value
