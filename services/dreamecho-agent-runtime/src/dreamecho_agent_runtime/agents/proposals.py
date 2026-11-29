"""Typed proposal values; state, payment and persistence operations are absent."""
from dataclasses import dataclass
import json
from typing import Any, Literal, TypedDict, TypeAlias


class DialogueProposal(TypedDict):
    kind: Literal["dialogue"]
    speakerCharacterId: str
    text: str
    audience: dict[str, Any]
    sourceManifest: dict[str, Any]


class ActionProposal(TypedDict):
    kind: Literal["world_action"]
    action: Literal["acknowledge_choice", "request_scene_transition", "request_item_use", "record_observation"]
    targetId: str
    basisObservationIds: list[str]
    expectedWorldRevision: int


class MemoryCandidateProposal(TypedDict):
    kind: Literal["memory_candidate"]
    layer: Literal["l1_working", "l2_session", "l3_episodic", "l4_semantic", "l5_relationship"]
    observerCharacterId: str
    summary: str
    evidenceGroupIds: list[str]
    sourceManifest: dict[str, Any]


class ProfileCandidateProposal(TypedDict):
    kind: Literal["profile_candidate"]
    fact: dict[str, Any]


class PresentationIntentProposal(TypedDict):
    kind: Literal["presentation_intent"]
    speakerCharacterId: str
    expression: Literal["neutral", "smile", "sad", "surprised", "concerned", "angry"]
    gesture: Literal["none", "nod", "shake_head", "wave", "point"]
    intensity: int


ProposalItem: TypeAlias = DialogueProposal | ActionProposal | MemoryCandidateProposal | ProfileCandidateProposal | PresentationIntentProposal


class AgentProposalWire(TypedDict):
    schemaVersion: Literal["1"]
    candidateId: str
    turnId: str
    runId: str
    planRevision: int
    stepId: str
    expectedWorldRevision: int
    expectedFence: int
    expectedAuthorityGeneration: int
    contextId: str
    contextHash: str
    proposalDigest: str
    outputAudience: dict[str, Any]
    items: list[ProposalItem]
    sourceManifest: dict[str, Any]
    governanceRevision: dict[str, int]


@dataclass(frozen=True, repr=False)
class AgentProposal:
    """Immutable serialized canonical value; a caller gets fresh nested structures."""
    wire_json: str

    def to_wire(self) -> AgentProposalWire:
        return json.loads(self.wire_json)

    def __repr__(self) -> str:
        body = self.to_wire()
        return f"AgentProposal(candidate_id={body['candidateId']!r}, step_id={body['stepId']!r})"


# The canonical RunProposal definition aliases AgentProposal as well.
RunProposal: TypeAlias = AgentProposal
