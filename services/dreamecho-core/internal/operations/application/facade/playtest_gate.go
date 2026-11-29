package facade

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	content "dreamecho.local/core/internal/content/application/facade"
	identity "dreamecho.local/core/internal/identity/application/facade"
	interaction "dreamecho.local/core/internal/interaction/application/facade"
	"dreamecho.local/core/internal/operations/ports"
	world "dreamecho.local/core/internal/world/application/facade"
)

// PrivatePlaytestGate is installed by trusted Core composition. It does not
// consume a Subject or allow an AUTHOR to impersonate the paired PLAYER.
type PrivatePlaytestGate struct {
	approved *ApprovedExperimentGate
	enabled  bool
	identity *identity.Service
	content  *content.Service
	world    *world.Service
	store    ports.Store
	verifier ports.AuthorityVerifier
}

func NewPrivatePlaytestGate(ids *identity.Service, ct *content.Service, w *world.Service, store ports.Store, verifier ports.AuthorityVerifier) *PrivatePlaytestGate {
	return &PrivatePlaytestGate{enabled: true, identity: ids, content: ct, world: w, store: store, verifier: verifier}
}

// NewDisabledPrivatePlaytestGate retains the persisted entry discriminator even
// when new private entry endpoints are disabled. Existing private worlds cannot
// continue through generic turn, worker or presentation paths. Starter entries
// remain usable without requiring any private-pair authority.
func NewDisabledPrivatePlaytestGate(w *world.Service) *PrivatePlaytestGate {
	return &PrivatePlaytestGate{world: w}
}

type EntryAdmission struct{ proof *entryAdmissionProof }
type entryAdmissionProof struct {
	approved               *content.ApprovedExperimentAdmitted
	gate                   *PrivatePlaytestGate
	scope                  Scope
	binding                world.EntryBinding
	grantID                string
	grant                  content.PlaytestGrantView
	admission              content.PlaytestAdmission
	authorizationExpiresAt time.Time
}

// Admit takes the exact Content grant barrier before callers take any Memory or
// branch locks. Every active transaction must retain this proof for Tail.
func (g *PrivatePlaytestGate) Admit(ctx context.Context, scope Scope) (EntryAdmission, error) {
	if g == nil || g.world == nil {
		return EntryAdmission{}, ErrAuthority
	}
	b, e := g.world.ReadEntryBinding(ctx, worldScope(scope))
	if e != nil {
		return EntryAdmission{}, e
	}
	p := &entryAdmissionProof{gate: g, scope: scope, binding: b}
	if b.Kind == "approved_experiment" {
		return g.admitApprovedExperiment(ctx, p)
	}
	if b.Kind == "development_fixture" {
		return EntryAdmission{p}, nil
	}
	if b.Kind != "private_playtest" {
		return EntryAdmission{}, ErrAuthority
	}
	if !g.enabled {
		return EntryAdmission{}, content.ErrPlaytestUnavailable
	}
	if g.identity == nil || g.content == nil || g.store == nil || g.verifier == nil {
		return EntryAdmission{}, ErrAuthority
	}
	var origin struct {
		Kind, GrantID string
		Version       struct{ ContentVersion string }
	}
	if json.Unmarshal(b.OriginJSON, &origin) != nil || origin.Kind != "private_playtest_content" || origin.GrantID == "" || origin.Version.ContentVersion != b.ContentVersion {
		return EntryAdmission{}, ErrInconsistent
	}
	binding, pair, e := readPlaytestPair(ctx, scope, g.identity, g.store, g.verifier)
	if e != nil {
		return EntryAdmission{}, e
	}
	if scope.PrincipalID != binding.Pairing.ViewerPrincipalID {
		return EntryAdmission{}, identity.ErrForbidden
	}
	cs := content.Scope{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID, Region: scope.Region}
	grant, e := g.content.ReadPrivatePlaytestMetadata(ctx, cs, origin.GrantID, binding)
	if errors.Is(e, content.ErrNotFound) {
		return EntryAdmission{}, content.ErrPlaytestUnavailable
	}
	if e != nil {
		return EntryAdmission{}, e
	}
	if grant.Metadata.Version.ContentVersion != b.ContentVersion || grant.Metadata.Version.ProjectionHash != b.IngressContentHash {
		return EntryAdmission{}, ErrInconsistent
	}
	p.admission, e = g.content.AdmitPrivatePlaytest(ctx, cs, origin.GrantID, binding)
	if e != nil {
		return EntryAdmission{}, e
	}
	p.grantID, p.grant = origin.GrantID, grant
	p.authorizationExpiresAt = playtestAuthorizationDeadline(pair)
	return EntryAdmission{p}, nil
}

func (g *PrivatePlaytestGate) Tail(ctx context.Context, scope Scope, a EntryAdmission) (time.Time, error) {
	p := a.proof
	if p == nil || p.gate != g || p.scope != scope {
		return time.Time{}, ErrAuthority
	}
	if p.binding.Kind == "approved_experiment" {
		return g.tailApprovedExperiment(ctx, p)
	}
	if p.binding.Kind == "development_fixture" {
		b, e := g.world.ReadEntryBinding(ctx, worldScope(scope))
		if e != nil || b.Kind != p.binding.Kind || b.ContentVersion != p.binding.ContentVersion || b.BindingHash != p.binding.BindingHash {
			return time.Time{}, ErrAuthority
		}
		return time.Time{}, nil
	}
	if !g.enabled {
		return time.Time{}, content.ErrPlaytestUnavailable
	}
	_, pair, e := readPlaytestPair(ctx, scope, g.identity, g.store, g.verifier)
	if e != nil {
		return time.Time{}, e
	}
	cs := content.Scope{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID, Region: scope.Region}
	if e = g.content.CheckPrivatePlaytestAdmission(ctx, cs, p.admission); e != nil {
		return time.Time{}, e
	}
	p.authorizationExpiresAt = playtestAuthorizationDeadline(pair)
	return pair.DatabaseNow, nil
}

func playtestAuthorizationDeadline(pair identity.PlaytestPairWitness) time.Time {
	var deadline time.Time
	for _, w := range []identity.PlaytestParticipantWitness{pair.Author, pair.Viewer} {
		for _, limit := range []*time.Time{w.MembershipValidUntil, w.ProofExpiresAt} {
			if limit == nil {
				return time.Time{}
			}
			if deadline.IsZero() || limit.Before(deadline) {
				deadline = *limit
			}
		}
	}
	return deadline
}

func (s *Service) admitEntry(ctx context.Context, scope Scope) (EntryAdmission, error) {
	if s.config.EntryGate == nil {
		return EntryAdmission{}, nil
	}
	return s.config.EntryGate.Admit(ctx, scope)
}
func (s *Service) tailEntry(ctx context.Context, scope Scope, a EntryAdmission) error {
	if s.config.EntryGate == nil {
		return nil
	}
	_, e := s.config.EntryGate.Tail(ctx, scope, a)
	return e
}

// Terminal metadata is inspected before active admission. This helper is only
// for Prepare/Commit; abort, reconciliation and provider evidence keep their
// separate locked closure paths and never require a live playtest grant.
func (s *Service) phaseEntry(ctx context.Context, scope Scope, id Identity) (EntryAdmission, *interaction.ControlSnapshot, error) {
	if s.config.EntryGate == nil {
		return EntryAdmission{}, nil, nil
	}
	if _, e := s.authority(ctx, scope, false); e != nil {
		return EntryAdmission{}, nil, e
	}
	state, e := s.config.Interaction.Inspect(ctx, interactionScope(scope), id)
	if e != nil {
		return EntryAdmission{}, nil, e
	}
	if terminal(state) {
		return EntryAdmission{}, &state, nil
	}
	a, e := s.admitEntry(ctx, scope)
	return a, nil, e
}

func (s *Service) activeWithin(ctx context.Context, scope Scope, fn func(context.Context) error) (Knowledge, error) {
	return s.activeWithinAdmission(ctx, scope, func(tx context.Context, _ EntryAdmission) error { return fn(tx) })
}

func (s *Service) activeWithinAdmission(ctx context.Context, scope Scope, fn func(context.Context, EntryAdmission) error) (Knowledge, error) {
	return s.config.UnitOfWork.Within(ctx, scope, func(tx context.Context) error {
		a, e := s.admitEntry(tx, scope)
		if e != nil {
			return e
		}
		if e = fn(tx, a); e != nil {
			return e
		}
		return s.tailEntry(tx, scope, a)
	})
}

func (s *Service) bindPresentationEntry(ctx context.Context, scope Scope, entry EntryAdmission, command *PresentationCommand) error {
	if s.config.EntryGate == nil {
		return nil
	}
	p := entry.proof
	if p == nil || p.gate != s.config.EntryGate || p.scope != scope || command == nil {
		return ErrAuthority
	}
	b := p.binding
	if (b.Kind != "development_fixture" && b.Kind != "private_playtest" && b.Kind != "approved_experiment") || b.ContentVersion == "" {
		return ErrInconsistent
	}
	command.ContentVersion = b.ContentVersion
	command.EntryKind = b.Kind
	if b.Kind == "approved_experiment" && p.approved != nil && p.approved.Grant.CompilerPolicy == "dreamecho.approved_experiment.public_projection.v2" {
		choices, err := s.readApprovedExperimentChoicesV2(ctx, scope, entry, command.ApprovedWorld, &command.Manifest)
		if err != nil {
			return err
		}
		command.PublicChoices = choices
	}
	if b.Kind == "private_playtest" && privateChoicePolicy(p.grant.Metadata.Version.CompilerPolicy) {
		choices, err := s.readApprovedPrivateChoices(ctx, scope, entry, command.ApprovedWorld, &command.Manifest)
		if err != nil {
			return err
		}
		command.PublicChoices = choices
	}
	return nil
}

func (s *Service) checkEntryTurnBudget(ctx context.Context, scope Scope, a EntryAdmission) error {
	if s.config.EntryGate == nil {
		return nil
	}
	p := a.proof
	if p == nil || p.gate != s.config.EntryGate || p.scope != scope {
		return ErrAuthority
	}
	if p.binding.Kind != "private_playtest" {
		return nil
	}
	counter, ok := s.config.Store.(ports.PlaytestTurnCounter)
	if !ok {
		return ErrInvalid
	}
	n, e := counter.CountPlaytestAcceptedTurns(ctx, scope)
	if e != nil {
		return e
	}
	if n >= 16 {
		return DetailedPublicFailure{PublicFailure: PublicFailure{409, "DREAMECHO_PRIVATE_PLAYTEST_LIMIT", false}, Details: map[string]any{"reason": "private_playtest_limit", "limit": "accepted_turns", "maximum": 16}}
	}
	return nil
}
