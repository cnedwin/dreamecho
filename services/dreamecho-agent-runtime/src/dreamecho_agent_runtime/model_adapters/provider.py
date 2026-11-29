"""Provider port. Network/vendor clients require separate explicit adapter admission."""
from dataclasses import dataclass
import json
from typing import Any, Protocol, Sequence

from dreamecho_agent_runtime.agents.proposals import ProposalItem


@dataclass(frozen=True, repr=False)
class ProviderRequest:
    step_id: str
    provider_call_id: str
    provider_idempotency_key: str
    context_json: str
    working_intent_json: str | None = None
    execution_manifest_json: str | None = None
    # Internal deadline from the already verified dispatch and both grants; not a new wire claim.
    deadline_at: str | None = None
    runtime_request_hash: str | None = None
    # Comes only from the signed consumed dispatch after Runtime validation.
    max_output_tokens: int | None = None

    @property
    def context_pack(self) -> dict[str, Any]:
        return json.loads(self.context_json)

    @property
    def source_manifest(self) -> dict[str, Any]:
        return (json.loads(self.execution_manifest_json) if self.execution_manifest_json is not None
                else self.context_pack["sourceManifest"])


class ProviderFailure(Exception):
    """Adapter has definitive evidence of a failed call, with no usable proposal."""


class Provider(Protocol):
    identity: str
    development_only: bool

    def generate(self, request: ProviderRequest) -> Sequence[ProposalItem]: ...


class DeterministicFixtureProvider:
    """Development/test fixture. Does not demonstrate AI output quality or inference."""
    identity = "deterministic-fixture:test-only"
    development_only = True

    def generate(self, request: ProviderRequest) -> list[ProposalItem]:
        context = request.context_pack
        items: list[ProposalItem] = [{"kind": "dialogue", "speakerCharacterId": context["readScope"]["observerCharacterId"],
                 "text": "Development fixture response.", "audience": context["outputAudience"],
                 "sourceManifest": request.source_manifest}]
        if context["outputAudience"]["kind"] == "public_scene":
            items.append({"kind": "presentation_intent", "speakerCharacterId": context["readScope"]["observerCharacterId"],
                          "expression": "smile", "gesture": "nod", "intensity": 67})
        return items
