package facade

import (
	"bytes"
	"encoding/json"
	"errors"
	"sort"
	"time"

	"dreamecho.local/core/internal/operations/domain"
)

const playerTextSafeCounter uint64 = 9007199254740991
const playerTextBudgetRawBytes = 65536
const playerTextBodyCanonicalBytes = 32768
const playerTextBindingRawBytes = 131072
const playerTextBindingCanonicalBytes = 65536

var ErrPlayerTextBudgetUnavailable = errors.New("player TEXT budget unavailable")

// PlayerTextBudgetInput is a server-only snapshot. Its construction is not
// authority to buy, route or send; actual persisted World/worker checks remain.
type PlayerTextBudgetInput struct {
	Scope                                                          Scope
	Identity                                                       Identity
	QuoteID, TaskHash, AcceptedRouteHash, InputSourceID, InputHash string
	ExecutionFence, AuthorityGeneration                            uint64
	AcceptedAt, DeadlineAt                                         string
	ActorCharacterIDs                                              []string
	PerCallMaxOutputTokens, PerCallSupplierUpperBoundMinor         uint64
	SupplierCurrency                                               string
}
type PreparedPlayerTextBudget struct {
	value     domain.PlayerTextTurnBudget
	canonical []byte
}

func (v PreparedPlayerTextBudget) Value() domain.PlayerTextTurnBudget {
	return domain.ClonePlayerTextTurnBudget(v.value)
}
func (v PreparedPlayerTextBudget) CanonicalJSON() []byte { return bytes.Clone(v.canonical) }

type DecodedPlayerTextDispatchBinding struct {
	value     domain.PlayerTextDispatchBinding
	canonical []byte
}

func (v DecodedPlayerTextDispatchBinding) Value() domain.PlayerTextDispatchBinding {
	return domain.ClonePlayerTextDispatchBinding(v.value)
}
func (v DecodedPlayerTextDispatchBinding) CanonicalJSON() []byte { return bytes.Clone(v.canonical) }

// CompilePlayerTextBudget freezes one call per actual enumerated actor. It
// never reads a current preference, owns a transaction or creates a send permit.
func CompilePlayerTextBudget(v CanonicalValidator, in PlayerTextBudgetInput) (PreparedPlayerTextBudget, error) {
	if !routingValidatorConfigured(v) {
		return PreparedPlayerTextBudget{}, ErrPlayerTextBudgetUnavailable
	}
	count := len(in.ActorCharacterIDs)
	if count < 1 || count > 3 || in.PerCallMaxOutputTokens < 1 || in.PerCallMaxOutputTokens > 32768 || in.PerCallSupplierUpperBoundMinor < 1 || in.PerCallSupplierUpperBoundMinor > playerTextSafeCounter/uint64(count) {
		return PreparedPlayerTextBudget{}, ErrInvalid
	}
	actors := append([]string(nil), in.ActorCharacterIDs...)
	sort.Strings(actors)
	b := domain.PlayerTextTurnBudgetBody{SchemaVersion: "1", Kind: "dreamecho.player_text.turn_budget.v1", Scope: domain.PlayerTextBudgetScope(in.Scope), TurnID: in.Identity.TurnID, RunID: in.Identity.RunID, CommitKey: in.Identity.CommitKey, RequestFingerprint: in.Identity.InputFingerprint, QuoteID: in.QuoteID, TaskHash: in.TaskHash, AcceptedRouteHash: in.AcceptedRouteHash, InputSourceID: in.InputSourceID, InputHash: in.InputHash, ExecutionFence: in.ExecutionFence, AuthorityGeneration: in.AuthorityGeneration, AcceptedAt: in.AcceptedAt, DeadlineAt: in.DeadlineAt, NormalCallLimit: uint64(count), TotalMaxOutputTokens: uint64(count) * in.PerCallMaxOutputTokens, SupplierCurrency: in.SupplierCurrency, TotalSupplierUpperBoundMinor: uint64(count) * in.PerCallSupplierUpperBoundMinor}
	for _, actor := range actors {
		b.Actors = append(b.Actors, domain.PlayerTextActorCallPlan{ActorCharacterID: actor, StepID: engineID("step", b.TurnID, actor), DispatchID: engineID("dispatch", b.TurnID, actor), ProviderCallID: engineID("providercall", b.TurnID, actor), ConsumptionOperationID: engineID("operation", b.TurnID, actor), CallAttempt: 1, MaxOutputTokens: in.PerCallMaxOutputTokens, SupplierUpperBoundMinor: in.PerCallSupplierUpperBoundMinor})
	}
	raw, e := json.Marshal(b)
	if e != nil {
		return PreparedPlayerTextBudget{}, ErrInvalid
	}
	contentHash, e := canonicalHash(raw)
	if e != nil {
		return PreparedPlayerTextBudget{}, ErrInvalid
	}
	envelope, e := json.Marshal(domain.PlayerTextTurnBudget{Body: b, ContentHash: contentHash})
	if e != nil {
		return PreparedPlayerTextBudget{}, ErrInvalid
	}
	return DecodePlayerTextBudget(v, envelope)
}

func playerTextDecodeRaw(v CanonicalValidator, raw []byte, definition string, rawLimit, canonicalLimit int) ([]byte, error) {
	if !routingValidatorConfigured(v) {
		return nil, ErrPlayerTextBudgetUnavailable
	}
	captured := bytes.Clone(raw)
	if routingScanInput(captured, rawLimit) != nil {
		return nil, ErrInvalid
	}
	// The dependency receives its own copy. It cannot replace the captured bytes
	// between original validation and canonical/hash checks.
	if v.Validate("#/$defs/"+definition, bytes.Clone(captured)) != nil {
		return nil, ErrInvalid
	}
	out, e := canonical(captured)
	if e != nil || len(out) > canonicalLimit {
		return nil, ErrInvalid
	}
	return out, nil
}
func playerTextBodyConsistent(b domain.PlayerTextTurnBudgetBody) bool {
	if len(b.Actors) < 1 || len(b.Actors) > 3 || b.NormalCallLimit != uint64(len(b.Actors)) {
		return false
	}
	accepted, e := time.Parse(time.RFC3339Nano, b.AcceptedAt)
	if e != nil {
		return false
	}
	deadline, e := time.Parse(time.RFC3339Nano, b.DeadlineAt)
	if e != nil || !accepted.Before(deadline) {
		return false
	}
	var output, supplier uint64
	for i, a := range b.Actors {
		if i > 0 && b.Actors[i-1].ActorCharacterID >= a.ActorCharacterID {
			return false
		}
		if a.CallAttempt != 1 || a.MaxOutputTokens < 1 || a.MaxOutputTokens > 32768 || a.MaxOutputTokens != b.Actors[0].MaxOutputTokens || a.SupplierUpperBoundMinor < 1 || a.SupplierUpperBoundMinor > playerTextSafeCounter-supplier {
			return false
		}
		if a.StepID != engineID("step", b.TurnID, a.ActorCharacterID) || a.DispatchID != engineID("dispatch", b.TurnID, a.ActorCharacterID) || a.ProviderCallID != engineID("providercall", b.TurnID, a.ActorCharacterID) || a.ConsumptionOperationID != engineID("operation", b.TurnID, a.ActorCharacterID) {
			return false
		}
		output += a.MaxOutputTokens
		supplier += a.SupplierUpperBoundMinor
	}
	return b.TotalMaxOutputTokens == output && b.TotalSupplierUpperBoundMinor == supplier
}
func playerTextEnvelopeConsistent(v domain.PlayerTextTurnBudget) bool {
	if !playerTextBodyConsistent(v.Body) {
		return false
	}
	raw, e := json.Marshal(v.Body)
	if e != nil || len(raw) > playerTextBodyCanonicalBytes {
		return false
	}
	actual, e := canonicalHash(raw)
	return e == nil && actual == v.ContentHash
}

func DecodePlayerTextBudget(v CanonicalValidator, raw []byte) (PreparedPlayerTextBudget, error) {
	canonicalJSON, e := playerTextDecodeRaw(v, raw, "PlayerTextTurnBudgetV1", playerTextBudgetRawBytes, playerTextBudgetRawBytes)
	if e != nil {
		return PreparedPlayerTextBudget{}, e
	}
	var value domain.PlayerTextTurnBudget
	if json.Unmarshal(canonicalJSON, &value) != nil || !playerTextEnvelopeConsistent(value) {
		return PreparedPlayerTextBudget{}, ErrInvalid
	}
	return PreparedPlayerTextBudget{value: domain.ClonePlayerTextTurnBudget(value), canonical: bytes.Clone(canonicalJSON)}, nil
}
func DecodePlayerTextDispatchBinding(v CanonicalValidator, raw []byte) (DecodedPlayerTextDispatchBinding, error) {
	canonicalJSON, e := playerTextDecodeRaw(v, raw, "PlayerTextDispatchBindingV1", playerTextBindingRawBytes, playerTextBindingCanonicalBytes)
	if e != nil {
		return DecodedPlayerTextDispatchBinding{}, e
	}
	var value domain.PlayerTextDispatchBinding
	if json.Unmarshal(canonicalJSON, &value) != nil || !playerTextEnvelopeConsistent(value.Budget) {
		return DecodedPlayerTextDispatchBinding{}, ErrInvalid
	}
	found := false
	for _, a := range value.Budget.Body.Actors {
		found = found || a.ActorCharacterID == value.ActorCharacterID
	}
	if !found {
		return DecodedPlayerTextDispatchBinding{}, ErrInvalid
	}
	accepted, e1 := time.Parse(time.RFC3339Nano, value.Budget.Body.AcceptedAt)
	deadline, e2 := time.Parse(time.RFC3339Nano, value.Budget.Body.DeadlineAt)
	authorized, e3 := time.Parse(time.RFC3339Nano, value.AuthorizedAt)
	expires, e4 := time.Parse(time.RFC3339Nano, value.ExpiresAt)
	if e1 != nil || e2 != nil || e3 != nil || e4 != nil || authorized.Before(accepted) || !authorized.Before(expires) || expires.After(deadline) {
		return DecodedPlayerTextDispatchBinding{}, ErrInvalid
	}
	return DecodedPlayerTextDispatchBinding{value: domain.ClonePlayerTextDispatchBinding(value), canonical: bytes.Clone(canonicalJSON)}, nil
}
