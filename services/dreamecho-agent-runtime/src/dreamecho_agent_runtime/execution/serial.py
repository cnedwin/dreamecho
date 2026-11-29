"""Serial actor orchestration. Core alone owns dispatch consumption and persistence."""
from copy import deepcopy
from dataclasses import dataclass
from datetime import datetime
import json
from threading import Lock
from typing import Any, Callable, Literal, Sequence

from dreamecho_agent_runtime.agents.director_method import execute_public_director_method
from dreamecho_agent_runtime.agents.proposals import AgentProposal, AgentProposalWire
from dreamecho_agent_runtime.agents.validation import validate_items
from dreamecho_agent_runtime.context import BoundaryViolation, CanonicalValidator, canonical_hash, validate_context
from dreamecho_agent_runtime.model_adapters.provider import Provider, ProviderFailure, ProviderRequest
from dreamecho_agent_runtime.model_adapters.persona_generation import build_private_result
from dreamecho_agent_runtime.model_adapters.persona_learning import validate_private_result
from dreamecho_agent_runtime.policy.authorization import AuthorizationVerifier


@dataclass(frozen=True, repr=False)
class ActorStep:
    context_pack: dict[str, Any]
    capability_grants: Sequence[dict[str, Any]]
    sent_dispatch: dict[str, Any]
    expected_world_revision: int
    current_working_intent: dict[str, Any] | None = None
    execution_source_manifest: dict[str, Any] | None = None


@dataclass(frozen=True)
class ExecutionResult:
    status: Literal["proposed", "rejected", "provider_failed", "provider_unknown"]
    proposals: tuple[AgentProposal, ...] = ()
    attempted_provider_call_ids: tuple[str, ...] = ()
    failed_step_id: str | None = None
    error_code: str | None = None
    fixture_only: bool = False
    # Internal detached per-attempt transport candidates, deliberately absent from old wire.
    text_observations: tuple[dict[str, Any] | None, ...] = ()
    private_persona_results: tuple[dict[str, Any], ...] = ()


def _candidate_id(body: dict[str, Any]) -> str:
    alphabet = "0123456789abcdefghjkmnpqrstvwxyz"
    value = int(canonical_hash(body).split(":")[1][:32], 16)
    encoded = ""
    for _ in range(26):
        encoded = alphabet[value & 31] + encoded
        value >>= 5
    return "de_candidate_" + encoded


def _deadline_key(value: str) -> tuple[str, str]:
    # Validated UTC timestamps retain nanoseconds, which datetime would truncate.
    whole, _, fraction = value[:-1].partition(".")
    return whole, fraction.ljust(9, "0")


class RuntimeExecutor:
    """One-use within this process. Core must enforce durable claim/recovery on restart."""

    def __init__(self, *, provider: Provider, validator: CanonicalValidator,
                 now: Callable[[], datetime], verifier: AuthorizationVerifier | None = None,
                 development_mode: bool = False, max_attempted_calls: int = 256):
        self._provider = provider
        self._validator = validator
        self._now = now
        self._verifier = verifier
        self._development_mode = development_mode
        self._max_attempted_calls = max_attempted_calls
        self._lock = Lock()
        self._used_steps: set[tuple[str, int, str]] = set()
        self._used_dispatches: set[str] = set()
        self._used_calls: set[str] = set()
        self._unknown_runs: set[str] = set()

    def execute_director_method(self, public_input, configuration):
        return execute_public_director_method(self._validator, public_input,
                                              configuration, now=self._now())

    def execute(self, steps: Sequence[ActorStep], *, persona_transport: bool = False) -> ExecutionResult:
        with self._lock:
            attempted: list[str] = []
            proposals: list[AgentProposal] = []
            transport_snapshots = []
            private_results = []
            current_step = None
            fixture_only = self._provider.development_only
            try:
                if fixture_only and not self._development_mode:
                    raise BoundaryViolation("fixture_provider_requires_development_mode")
                if not 1 <= len(steps) <= 4:
                    raise BoundaryViolation("actor_step_count_invalid")
                if len(self._used_calls) + len(steps) > self._max_attempted_calls:
                    raise BoundaryViolation("runtime_run_call_limit")
                # Snapshot input before proof validation so provider/caller mutation cannot change admitted input.
                admitted = deepcopy(list(steps))
                batch_steps, batch_dispatches, batch_calls = set(), set(), set()
                batch_identity = None
                for step in admitted:
                    current_step = None
                    validate_context(self._validator, step.context_pack, step.capability_grants,
                                     step.sent_dispatch, now=self._now(), verifier=self._verifier,
                                     working_intent=step.current_working_intent,
                                     execution_manifest=step.execution_source_manifest)
                    context, dispatch = step.context_pack, step.sent_dispatch
                    if "personaLearning" in context:
                        if not persona_transport or not getattr(self._provider, "persona_result_supported", False) or type(dispatch["budget"].get("maxOutputTokens")) is not int or dispatch["budget"]["maxOutputTokens"] < 2048:
                            raise BoundaryViolation("persona_transport_or_budget_required")
                        build_private_result(self._validator, context, [])
                    current_step = dispatch["stepId"]
                    if context["runId"] in self._unknown_runs:
                        raise BoundaryViolation("run_has_unknown_provider_outcome")
                    if context["role"] != "actor" or dispatch["providerIdentity"] != self._provider.identity:
                        raise BoundaryViolation("actor_provider_identity_denied")
                    if (isinstance(step.expected_world_revision, bool) or
                            not isinstance(step.expected_world_revision, int) or
                            context["worldPerception"]["worldRevision"] != step.expected_world_revision):
                        raise BoundaryViolation("world_revision_mismatch")
                    identity = (context["runId"], context["turnId"], dispatch["planRevision"],
                                dispatch["executionFence"], dispatch["authorityGeneration"],
                                step.expected_world_revision, canonical_hash(context["readScope"]["scope"]))
                    if batch_identity is None:
                        batch_identity = identity
                    if identity != batch_identity:
                        raise BoundaryViolation("mixed_batch_identity")
                    step_key = (context["runId"], dispatch["planRevision"], dispatch["stepId"])
                    dispatch_id, call_id = dispatch["dispatchAuthorizationId"], dispatch["providerCallId"]
                    if (step_key in self._used_steps | batch_steps or
                            dispatch_id in self._used_dispatches | batch_dispatches or
                            call_id in self._used_calls | batch_calls):
                        raise BoundaryViolation("provider_call_already_attempted")
                    batch_steps.add(step_key)
                    batch_dispatches.add(dispatch_id)
                    batch_calls.add(call_id)
                for step in admitted:
                    context, dispatch = step.context_pack, step.sent_dispatch
                    current_step = None
                    # Recheck time/proofs immediately before this step crosses the provider boundary.
                    validate_context(self._validator, context, step.capability_grants, dispatch,
                                     now=self._now(), verifier=self._verifier,
                                     working_intent=step.current_working_intent,
                                     execution_manifest=step.execution_source_manifest)
                    current_step = dispatch["stepId"]
                    self._used_steps.add((context["runId"], dispatch["planRevision"], current_step))
                    self._used_dispatches.add(dispatch["dispatchAuthorizationId"])
                    self._used_calls.add(dispatch["providerCallId"])
                    attempted.append(dispatch["providerCallId"])
                    request = ProviderRequest(step_id=current_step, provider_call_id=dispatch["providerCallId"],
                                              provider_idempotency_key=dispatch["providerIdempotencyKey"],
                                              context_json=json.dumps(context, ensure_ascii=False, allow_nan=False),
                                              working_intent_json=(json.dumps(step.current_working_intent,
                                                  ensure_ascii=False, allow_nan=False)
                                                  if step.current_working_intent is not None else None),
                                              execution_manifest_json=(json.dumps(step.execution_source_manifest,
                                                  ensure_ascii=False, allow_nan=False)
                                                  if step.execution_source_manifest is not None else None),
                                              deadline_at=min([dispatch["expiresAt"], *[g["expiresAt"] for g in step.capability_grants]],
                                                  key=_deadline_key), runtime_request_hash=dispatch["requestHash"],
                                              max_output_tokens=dispatch["budget"].get("maxOutputTokens"))
                    def capture_transport():
                        if getattr(self._provider, "text_observation_supported", False):
                            transport_snapshots.append(deepcopy(self._provider.transport_observation(
                                request.provider_call_id, request.runtime_request_hash)))
                    try:
                        generated = self._provider.generate(request)
                        if "personaLearning" in context:
                            private_result = deepcopy(getattr(generated, "private_persona_result", None))
                            validate_private_result(self._validator, context, private_result)
                            private_results.append(private_result)
                        items = deepcopy(list(generated))
                    except ProviderFailure:
                        capture_transport()
                        return ExecutionResult("provider_failed", attempted_provider_call_ids=tuple(attempted),
                                               failed_step_id=current_step, error_code="provider_failed",
                                               fixture_only=fixture_only, text_observations=tuple(transport_snapshots))
                    except Exception:
                        capture_transport()
                        self._unknown_runs.add(context["runId"])
                        return ExecutionResult("provider_unknown", attempted_provider_call_ids=tuple(attempted),
                                               failed_step_id=current_step, error_code="provider_outcome_unknown",
                                               fixture_only=fixture_only, text_observations=tuple(transport_snapshots))
                    capture_transport()
                    manifest = (step.execution_source_manifest if step.execution_source_manifest is not None
                                else context["sourceManifest"])
                    validate_items(self._validator, items, context, manifest)
                    wire: AgentProposalWire = {
                        "schemaVersion": "1", "candidateId": _candidate_id({"dispatch": dispatch, "items": items}),
                        "turnId": context["turnId"], "runId": context["runId"],
                        "planRevision": dispatch["planRevision"], "stepId": current_step,
                        "expectedWorldRevision": step.expected_world_revision,
                        "expectedFence": dispatch["executionFence"],
                        "expectedAuthorityGeneration": dispatch["authorityGeneration"],
                        "contextId": context["contextId"], "contextHash": context["contextReceipt"]["contextHash"],
                        "proposalDigest": "", "outputAudience": deepcopy(context["outputAudience"]),
                        "items": items, "sourceManifest": deepcopy(manifest),
                        "governanceRevision": deepcopy(context["governanceRevision"])}
                    wire["proposalDigest"] = canonical_hash({k: v for k, v in wire.items() if k != "proposalDigest"})
                    self._validator.validate("AgentProposal", wire)
                    proposals.append(AgentProposal(json.dumps(wire, ensure_ascii=False, allow_nan=False)))
                return ExecutionResult("proposed", tuple(proposals), tuple(attempted), fixture_only=fixture_only,
                                       text_observations=tuple(transport_snapshots), private_persona_results=tuple(private_results))
            except BoundaryViolation as error:
                return ExecutionResult("provider_failed" if attempted else "rejected",
                                       attempted_provider_call_ids=tuple(attempted), failed_step_id=current_step,
                                       error_code=str(error), fixture_only=fixture_only, text_observations=tuple(transport_snapshots))
            except Exception:
                # Never reflect provider bodies, exception text, or input values in errors.
                if attempted:
                    self._unknown_runs.add(admitted[0].context_pack["runId"])
                return ExecutionResult("provider_unknown" if attempted else "rejected",
                                       attempted_provider_call_ids=tuple(attempted), failed_step_id=current_step,
                                       error_code="runtime_boundary_error", fixture_only=fixture_only, text_observations=tuple(transport_snapshots))
