package facade

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	"encoding/json"
	"time"
)

type ActorPrivateApproval = domain.ActorPrivateApproval
type ActorPublicCertificate = domain.ActorPublicCertificate
type ActorPrivateCastPlan = domain.ActorPrivateCastPlan
type ActorPrivateStageRecord = ports.ActorPrivateStageRecord
type ActorPrivateOption = domain.ActorPrivateOption
type ActorPrivateStagePlan = domain.ActorPrivateStagePlan
type ActorPrivateCastProcurementTerms = domain.ActorPrivateCastProcurementTerms
type ActorPrivateQuoteBinding = domain.ActorPrivateQuoteBinding

func BindActorPrivateQuote(t ActorPrivateCastProcurementTerms, q ActorPrivateQuoteBinding, now time.Time) (ActorPrivateCastPlan, error) {
	return domain.BindActorPrivateQuote(t, q, now)
}

// This service operates only inside the coordinator's current guarded UOW. It
// neither sends nor writes World/Commerce. Distinct dispatch permits are issued
// by the existing coordinator after these checks and actual budget binding.
type ActorPrivatePlannerService struct {
	boundary  ports.ActorPrivateBoundary
	store     ports.ActorPrivatePlannerStore
	validator CanonicalValidator
	hasher    ports.ActorPrivateHasher
	now       func() time.Time
}

func NewActorPrivatePlannerService(b ports.ActorPrivateBoundary, s ports.ActorPrivatePlannerStore, v CanonicalValidator, now func() time.Time, hasher ports.ActorPrivateHasher) (*ActorPrivatePlannerService, error) {
	if !routingDependencyPresent(b) || !routingDependencyPresent(s) || !routingValidatorConfigured(v) || now == nil || !routingDependencyPresent(hasher) {
		return nil, domain.ErrActorPrivateUnavailable
	}
	return &ActorPrivatePlannerService{boundary: b, store: s, validator: v, now: now, hasher: hasher}, nil
}

// Prepare refuses plan growth and binds exactly the selected actor's private
// stage. Raw contexts are returned only to the private runtime transport.
func (s *ActorPrivatePlannerService) Prepare(ctx context.Context, scope Scope, id Identity, p ActorPrivateCastPlan, actor string) (json.RawMessage, ActorPrivateStageRecord, error) {
	var zero ActorPrivateStageRecord
	if s == nil || p.Validate(s.now()) != nil {
		return nil, zero, domain.ErrActorPrivateUnavailable
	}
	var stage *domain.ActorPrivateStagePlan
	var quotedActor domain.ActorPrivateCastMember
	for _, a := range p.Actors {
		if a.ActorCharacterID == actor && a.Mode == "private_then_public" {
			v := a.Stages[0]
			stage = &v
			quotedActor = a
		}
	}
	if stage == nil {
		return nil, zero, domain.ErrActorPrivateUnavailable
	}
	// Original SENT/UNKNOWN/received records are read-only. Recovery must not
	// rebuild another private ContextPack or ask another provider.
	previous, e := s.store.ReadActorPrivateStage(ctx, scope, stage.DispatchID)
	if e == nil {
		return nil, previous, domain.ErrDispatchPending
	}
	if e != domain.ErrNotFound {
		return nil, zero, e
	}
	budgets, ok := s.store.(ports.ActorPrivateCastBudgetStore)
	if !ok {
		return nil, zero, domain.ErrActorPrivateUnavailable
	}
	accepted, acceptedHash, e := budgets.ReadActorPrivateAcceptedCast(ctx, scope, domain.Identity(id))
	if e != nil {
		return nil, zero, e
	}
	requestedRaw, e := json.Marshal(p)
	if e != nil {
		return nil, zero, e
	}
	requestedHash, e := s.hasher.CanonicalHash(requestedRaw)
	if e != nil || requestedHash != acceptedHash {
		return nil, zero, domain.ErrActorPrivateStale
	}
	acceptedRaw, e := json.Marshal(accepted)
	if e != nil {
		return nil, zero, e
	}
	actualHash, e := s.hasher.CanonicalHash(acceptedRaw)
	if e != nil || actualHash != acceptedHash {
		return nil, zero, domain.ErrActorPrivateStale
	}
	approval, e := s.boundary.ReadCurrentActorApproval(ctx, scope, domain.Identity(id), actor)
	if e != nil {
		return nil, zero, e
	}
	if !approval.PrivateReadAllowed || !approval.PrivatePlanningAllowed || approval.ActorCharacterID != actor || approval.ReleaseHash != p.ReleaseHash || approval.DispatchID != stage.DispatchID || approval.PrivateReadConsentHash != quotedActor.PrivateReadConsentHash || approval.PrivatePlanningConsentHash != quotedActor.PrivatePlanningConsentHash {
		return nil, zero, domain.ErrActorPrivateUnavailable
	}
	raw, e := s.boundary.ReadPrivateContext(ctx, scope, domain.Identity(id), approval)
	if e != nil {
		return nil, zero, e
	}
	if s.validator.Validate("#/$defs/ContextPack", raw) != nil {
		return nil, zero, domain.ErrActorPrivateRejected
	}
	var contextView struct {
		Role, TurnID, RunID string
		ReadScope           struct{ Kind, ObserverCharacterID, Purpose, SceneID string }
		OutputAudience      struct {
			Kind, ObserverCharacterID string
			AudienceRevision          uint64
		}
		ContextReceipt struct{ ContextHash string }
		SourceManifest struct{ ManifestHash string }
	}
	if json.Unmarshal(raw, &contextView) != nil || contextView.Role != "actor" || contextView.TurnID != id.TurnID || contextView.RunID != id.RunID || contextView.ReadScope.Purpose != "character_response" || contextView.ReadScope.SceneID != approval.SceneID || contextView.OutputAudience.AudienceRevision != approval.WorldRevision || contextView.ReadScope.Kind != "character" || contextView.ReadScope.ObserverCharacterID != actor || contextView.OutputAudience.Kind != "private_character" || contextView.OutputAudience.ObserverCharacterID != actor {
		return nil, zero, domain.ErrActorPrivateRejected
	}
	if approval.ContextHash != "" && approval.ContextHash != contextView.ContextReceipt.ContextHash || approval.ManifestHash != "" && approval.ManifestHash != contextView.SourceManifest.ManifestHash {
		return nil, zero, domain.ErrActorPrivateStale
	}
	approval.ContextHash = contextView.ContextReceipt.ContextHash
	approval.ManifestHash = contextView.SourceManifest.ManifestHash
	encoded, e := json.Marshal(p)
	if e != nil {
		return nil, zero, e
	}
	hash, e := s.hasher.CanonicalHash(encoded)
	if e != nil {
		return nil, zero, e
	}
	record := ActorPrivateStageRecord{Scope: scope, Identity: domain.Identity(id), ActorCharacterID: actor, Stage: "private_planner", PlanHash: hash, DispatchID: stage.DispatchID, ProviderCallID: stage.ProviderCallID, ContextHash: approval.ContextHash, ManifestHash: approval.ManifestHash, Fence: approval.Fence, AuthorityGeneration: approval.AuthorityGeneration, State: "PREPARED"}
	// RequestHash is set by BindRequest once the actual HMAC task is constructed;
	// a PREPARED row without exact binding cannot transition to SENT in SQL.
	if e = s.store.PrepareActorPrivateStage(ctx, record); e != nil {
		return nil, zero, e
	}
	if e = s.store.BindActorPrivateStageOptions(ctx, scope, record.DispatchID, approval.Options); e != nil {
		return nil, zero, e
	}
	optionsRaw, e := json.Marshal(approval.Options)
	if e != nil {
		return nil, zero, e
	}
	record.OptionsHash, e = s.hasher.CanonicalHash(optionsRaw)
	if e != nil {
		return nil, zero, e
	}
	return raw, record, nil
}

func (s *ActorPrivatePlannerService) Declassify(ctx context.Context, scope Scope, id Identity, actor, dispatch, certificateID string, selection []byte) (ActorPublicCertificate, error) {
	var zero ActorPublicCertificate
	if s == nil {
		return zero, domain.ErrActorPrivateUnavailable
	}
	r, e := s.store.ReadActorPrivateStage(ctx, scope, dispatch)
	if e != nil {
		return zero, e
	}
	if r.Identity != domain.Identity(id) || r.ActorCharacterID != actor || r.Stage != "private_planner" || r.State != "RECEIVED" {
		return zero, domain.ErrActorPrivateStale
	}
	a, e := s.boundary.ReadCurrentActorApproval(ctx, scope, domain.Identity(id), actor)
	if e != nil {
		return zero, e
	}
	if a.DispatchID != dispatch || a.ContextHash != r.ContextHash || a.ManifestHash != r.ManifestHash || a.Fence != r.Fence || a.AuthorityGeneration != r.AuthorityGeneration {
		return zero, domain.ErrActorPrivateStale
	}
	cert, e := domain.ApproveActorPrivateSelection(selection, a, certificateID, s.now())
	if e != nil {
		return zero, e
	}
	decoded, e := domain.DecodeActorPrivateSelection(selection, a.Options)
	if e != nil || decoded.OptionIDs[0] != r.SelectedOptionID {
		return zero, domain.ErrActorPrivateStale
	}
	optionsRaw, e := json.Marshal(a.Options)
	if e != nil {
		return zero, e
	}
	optionsHash, e := s.hasher.CanonicalHash(optionsRaw)
	if e != nil || optionsHash != r.OptionsHash {
		return zero, domain.ErrActorPrivateStale
	}
	if e = s.boundary.SealPublicCertificate(ctx, scope, domain.Identity(id), a, cert); e != nil {
		return zero, e
	}
	if e = s.store.TransitionActorPrivateStage(ctx, scope, dispatch, "RECEIVED", "APPROVED"); e != nil {
		return zero, e
	}
	return cert, nil
}

func (s *ActorPrivatePlannerService) PublicInput(ctx context.Context, scope Scope, id Identity, c ActorPublicCertificate) (json.RawMessage, error) {
	if s == nil {
		return nil, domain.ErrActorPrivateUnavailable
	}
	raw, e := s.boundary.ReadFreshPublicContext(ctx, scope, domain.Identity(id), c)
	if e != nil {
		return nil, e
	}
	if s.validator.Validate("#/$defs/ContextPack", raw) != nil {
		return nil, domain.ErrActorPrivateRejected
	}
	var v struct {
		ReadScope struct {
			Kind        string
			Permissions []string
		}
		OutputAudience     struct{ Kind string }
		CharacterBootstrap json.RawMessage
	}
	if json.Unmarshal(raw, &v) != nil || v.OutputAudience.Kind != "public_scene" || len(v.CharacterBootstrap) != 0 && string(v.CharacterBootstrap) != "null" {
		return nil, domain.ErrActorPrivateRejected
	}
	for _, p := range v.ReadScope.Permissions {
		if p == "private_body.read" {
			return nil, domain.ErrActorPrivateRejected
		}
	}
	// Only this newly compiled PUBLIC pack and certificate cross the boundary.
	return json.Marshal(struct {
		SchemaVersion     string                 `json:"schemaVersion"`
		ContextPack       json.RawMessage        `json:"contextPack"`
		PublicCertificate ActorPublicCertificate `json:"publicCertificate"`
	}{"1", raw, c})
}
