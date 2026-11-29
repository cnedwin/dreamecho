package facade

import (
	"context"
	memory "dreamecho.local/core/internal/memory/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	world "dreamecho.local/core/internal/world/application/facade"
	"encoding/json"
	"errors"
)

type ActorPrivateBoundaryConfig struct {
	Coordinator                  *Service
	Store                        ports.ActorPrivateDispatchStore
	PolicyVersion, BudgetVersion string
	MaxContextBytes              int
}
type ActorPrivateCoreBoundary struct{ config ActorPrivateBoundaryConfig }

var _ ports.ActorPrivateBoundary = (*ActorPrivateCoreBoundary)(nil)

func NewActorPrivateCoreBoundary(c ActorPrivateBoundaryConfig) (*ActorPrivateCoreBoundary, error) {
	if c.Coordinator == nil || !c.Coordinator.ready() || !routingDependencyPresent(c.Coordinator.config.ActorPrivateHasher) || !routingDependencyPresent(c.Store) || !engineHash(c.PolicyVersion) || !engineHash(c.BudgetVersion) || c.MaxContextBytes < 1024 || c.MaxContextBytes > 1048576 {
		return nil, domain.ErrActorPrivateUnavailable
	}
	return &ActorPrivateCoreBoundary{config: c}, nil
}
func actorPrivatePresent(w world.WorldState, actor string) bool {
	for _, id := range w.PresentCharacterIDs {
		if id == actor {
			return true
		}
	}
	return false
}
func (b *ActorPrivateCoreBoundary) ReadCurrentActorApproval(ctx context.Context, v domain.Scope, id domain.Identity, actor string) (domain.ActorPrivateApproval, error) {
	var out domain.ActorPrivateApproval
	s := b.config.Coordinator
	authority, branch, turn, e := s.lockPhase(ctx, v, Identity(id))
	if e != nil {
		return out, e
	}
	if terminal(turn) || turn.Prepared != nil || branch.ActiveTurnID != id.TurnID || branch.Revision != turn.Accepted.AcceptedRevision {
		return out, domain.ErrActorPrivateStale
	}
	plan, _, e := b.config.Store.ReadActorPrivateAcceptedCast(ctx, v, id)
	if e != nil {
		return out, e
	}
	if plan.Validate(s.config.Now()) != nil {
		return out, domain.ErrActorPrivateStale
	}
	var member *domain.ActorPrivateCastMember
	for _, a := range plan.Actors {
		if a.ActorCharacterID == actor {
			copy := a
			member = &copy
		}
	}
	if member == nil || member.Mode != "private_then_public" {
		return out, domain.ErrActorPrivateUnavailable
	}
	state, e := s.config.World.Read(ctx, worldScope(v))
	if e != nil {
		return out, e
	}
	if !actorPrivatePresent(state, actor) || state.Revision != branch.Revision {
		return out, domain.ErrActorPrivateStale
	}
	binding, e := b.config.Store.ReadActorPrivatePolicyBinding(ctx, v, actor, plan.ReleaseHash)
	if e != nil {
		return out, e
	}
	var config struct {
		CharacterID, Mode, PrivateModelKey, PublicModelKey string
		PrivateReadConsent, PrivatePlanningConsent         bool
		PublicInstructionDisclosure                        []string
	}
	if json.Unmarshal(binding.Configuration, &config) != nil || config.CharacterID != actor || config.Mode != "private_then_public" || !config.PrivateReadConsent || !config.PrivatePlanningConsent || config.PrivateModelKey != member.Stages[0].ModelKey || config.PublicModelKey != member.Stages[1].ModelKey || binding.PrivateReadConsentHash != member.PrivateReadConsentHash || binding.PrivatePlanningConsentHash != member.PrivatePlanningConsentHash {
		return out, domain.ErrActorPrivateUnavailable
	}
	until := binding.ExpiresAt
	if plan.ExpiresAt.Before(until) {
		until = plan.ExpiresAt
	}
	out = domain.ActorPrivateApproval{ActorCharacterID: actor, SceneID: state.SceneID, WorldRevision: state.Revision, Fence: turn.Fence, AuthorityGeneration: authority.Generation, ReleaseHash: binding.ReleaseHash, RoleConsentHash: binding.RoleConsentHash, PrivateReadConsentHash: binding.PrivateReadConsentHash, PrivatePlanningConsentHash: binding.PrivatePlanningConsentHash, DisclosurePolicyHash: binding.PolicyHash, PrivateReadAllowed: true, PrivatePlanningAllowed: true, DispatchID: member.Stages[0].DispatchID, ValidUntil: until}
	old, e := b.config.Store.ReadActorPrivateStage(ctx, v, out.DispatchID)
	if e == nil {
		if old.Identity != id || old.ActorCharacterID != actor || old.Fence != turn.Fence || old.AuthorityGeneration != authority.Generation {
			return out, domain.ErrActorPrivateStale
		}
		out.ContextHash = old.ContextHash
		out.ManifestHash = old.ManifestHash
		out.Options, e = b.config.Store.ReadActorPrivateStageOptions(ctx, v, out.DispatchID)
		if e != nil {
			return out, e
		}
	} else if !errors.Is(e, domain.ErrNotFound) {
		return out, e
	} else {
		// V1 offers speech guidance only. It cannot execute items, relationship writes,
		// profiles, purchases, or a fabricated World action. Silence has no validated
		// dialogue realization in the current engine, so that route stays unavailable.
		for _, code := range config.PublicInstructionDisclosure {
			if !domain.ActorPrivateInstructionAllowed(code) {
				continue
			}
			option, e := newPublicID("option")
			if e != nil {
				return out, e
			}
			action, e := newPublicID("action")
			if e != nil {
				return out, e
			}
			out.Options = append(out.Options, domain.ActorPrivateOption{OptionID: option, ActionID: action, PublicInstruction: code})
		}
	}
	permitted := map[string]bool{}
	for _, code := range config.PublicInstructionDisclosure {
		permitted[code] = true
	}
	for _, o := range out.Options {
		if !permitted[o.PublicInstruction] || o.TargetID != "" {
			return out, domain.ErrActorPrivateStale
		}
		out.DisclosedOptionIDs = append(out.DisclosedOptionIDs, o.OptionID)
	}
	if len(out.Options) == 0 {
		return out, domain.ErrActorPrivateUnavailable
	}
	return out, nil
}
func (b *ActorPrivateCoreBoundary) compile(ctx context.Context, v domain.Scope, id domain.Identity, actor string, w world.WorldState, projection string, sources []memory.SourceRef) (memory.CompileCommand, error) {
	contextID, e := newPublicID("context")
	if e != nil {
		return memory.CompileCommand{}, e
	}
	items := []string{}
	for _, i := range w.Inventory {
		if i.Quantity > 0 {
			items = append(items, i.ItemID)
		}
	}
	return memory.CompileCommand{ContextID: contextID, TurnID: id.TurnID, RunID: id.RunID, SceneID: w.SceneID, Role: "actor", Projection: projection, ObserverID: actor, Purpose: "character_response", PolicyVersion: b.config.PolicyVersion, BudgetVersion: b.config.BudgetVersion, ParticipantCharacterIDs: append([]string(nil), w.PresentCharacterIDs...), World: memory.WorldPerception{SceneID: w.SceneID, WorldRevision: w.Revision, VisibleCharacterIDs: append([]string(nil), w.PresentCharacterIDs...), VisibleItemIDs: items, AllowedActions: []string{"say"}, ObservationRefs: []string{}, Sources: append([]memory.SourceRef(nil), sources...)}, MaxBytes: b.config.MaxContextBytes}, nil
}
func (b *ActorPrivateCoreBoundary) ReadPrivateContext(ctx context.Context, v domain.Scope, id domain.Identity, a domain.ActorPrivateApproval) (json.RawMessage, error) {
	s := b.config.Coordinator
	_, _, turn, e := s.lockPhase(ctx, v, Identity(id))
	if e != nil {
		return nil, e
	}
	input, e := s.config.Memory.ReadSourceBody(ctx, memoryScope(v), turn.Accepted.InputSourceID)
	if e != nil {
		return nil, e
	}
	w, e := s.config.World.Read(ctx, worldScope(v))
	if e != nil {
		return nil, e
	}
	if w.Revision != a.WorldRevision || w.SceneID != a.SceneID || !actorPrivatePresent(w, a.ActorCharacterID) {
		return nil, domain.ErrActorPrivateStale
	}
	c, e := b.compile(ctx, v, id, a.ActorCharacterID, w, "private", []memory.SourceRef{input.Ref})
	if e != nil {
		return nil, e
	}
	result, e := b.config.Coordinator.config.Memory.CompileActorPrivatePlanning(ctx, memoryScope(v), memory.ActorPrivateContextCommand{Compile: c, ReleaseHash: a.ReleaseHash})
	if e != nil {
		return nil, e
	}
	return result.JSON, nil
}
func (b *ActorPrivateCoreBoundary) SealPublicCertificate(ctx context.Context, v domain.Scope, id domain.Identity, a domain.ActorPrivateApproval, c domain.ActorPublicCertificate) error {
	s := b.config.Coordinator
	// Quotation/send expiry is not the lifetime of governed public content.
	// Preserve the independently granted disclosure lease; Memory clips it to
	// every original source/disclosure lease and SQL rechecks the complete DAG.
	binding, e := b.config.Store.ReadActorPrivatePolicyBinding(ctx, v, a.ActorCharacterID, a.ReleaseHash)
	if e != nil {
		return e
	}
	if binding.RoleConsentHash != a.RoleConsentHash || binding.PolicyHash != a.DisclosurePolicyHash || binding.PrivateReadConsentHash != a.PrivateReadConsentHash || binding.PrivatePlanningConsentHash != a.PrivatePlanningConsentHash {
		return domain.ErrActorPrivateStale
	}
	ingress, e := s.config.Memory.ReadApprovedExperimentIngress(ctx, memoryScope(v))
	if e != nil {
		return e
	}
	source, e := newPublicID("source")
	if e != nil {
		return e
	}
	raw, e := json.Marshal(c)
	if e != nil {
		return e
	}
	_, e = s.config.Memory.SealActorPublicDeclassification(ctx, memoryScope(v), memory.ActorPublicDeclassification{CertificateID: c.CertificateID, ActorCharacterID: a.ActorCharacterID, SceneID: a.SceneID, PublicSourceID: source, TurnID: id.TurnID, RunID: id.RunID, DispatchID: a.DispatchID, PrivateContextHash: a.ContextHash, PrivateManifestHash: a.ManifestHash, ReleaseHash: a.ReleaseHash, RoleConsentHash: a.RoleConsentHash, DisclosurePolicyHash: a.DisclosurePolicyHash, WorldRevision: a.WorldRevision, Fence: a.Fence, AuthorityGeneration: a.AuthorityGeneration, PublicJSON: raw, PublicIngress: ingress.Source, ExpiresAt: binding.ExpiresAt})
	return e
}
func (b *ActorPrivateCoreBoundary) ReadFreshPublicContext(ctx context.Context, v domain.Scope, id domain.Identity, c domain.ActorPublicCertificate) (json.RawMessage, error) {
	s := b.config.Coordinator
	source, e := s.config.Memory.ReadActorPublicDeclassification(ctx, memoryScope(v), c.CertificateID)
	if e != nil {
		return nil, e
	}
	raw, e := json.Marshal(c)
	if e != nil {
		return nil, e
	}
	hash, e := s.config.ActorPrivateHasher.CanonicalHash(raw)
	if e != nil || hash != source.Ref.ContentHash {
		return nil, domain.ErrActorPrivateStale
	}
	w, e := s.config.World.Read(ctx, worldScope(v))
	if e != nil {
		return nil, e
	}
	if w.Revision != c.WorldRevision || w.SceneID != c.SceneID || !actorPrivatePresent(w, c.ActorCharacterID) {
		return nil, domain.ErrActorPrivateStale
	}
	command, e := b.compile(ctx, v, id, c.ActorCharacterID, w, "public", []memory.SourceRef{source.Ref})
	if e != nil {
		return nil, e
	}
	result, e := s.config.Memory.Compile(ctx, memoryScope(v), command)
	if e != nil {
		return nil, e
	}
	return result.JSON, nil
}
