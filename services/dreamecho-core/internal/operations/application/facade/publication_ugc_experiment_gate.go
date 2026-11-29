package facade

import (
	"context"
	"encoding/json"
	"time"

	content "dreamecho.local/core/internal/content/application/facade"
	"dreamecho.local/core/internal/operations/ports"
	world "dreamecho.local/core/internal/world/application/facade"
)

// ApprovedExperimentGate is an independent Content authority. Installing it does
// not enable private rehearsal or borrow an AUTHOR's pairing or spending lane.
type ApprovedExperimentGate struct {
	content *content.PublicationUGCService
	core    *Service
}

func (s *Service) lockApprovedExperimentCreation(ctx context.Context, scope Scope, key string) error {
	st, ok := s.config.Store.(ports.ApprovedExperimentCommandLocker)
	if !ok {
		return ErrAuthority
	}
	return st.LockApprovedExperimentCreation(ctx, scope, key)
}

func (g *PrivatePlaytestGate) ConfigureApprovedExperiment(ct *content.PublicationUGCService, core *Service) {
	if g != nil {
		g.approved = &ApprovedExperimentGate{content: ct, core: core}
	}
}

func (g *PrivatePlaytestGate) admitApprovedExperiment(ctx context.Context, p *entryAdmissionProof) (EntryAdmission, error) {
	if g.approved == nil || g.approved.content == nil || g.approved.core == nil || p == nil || p.gate != g {
		return EntryAdmission{}, ErrAuthority
	}
	if _, err := g.approved.core.authority(ctx, p.scope, false); err != nil {
		return EntryAdmission{}, err
	}
	var origin struct {
		Kind  string
		Grant content.ApprovedExperimentGrant
	}
	if json.Unmarshal(p.binding.OriginJSON, &origin) != nil || origin.Kind != "approved_experiment_content" || (origin.Grant.CompilerPolicy != content.ApprovedExperimentPolicyV1 && origin.Grant.CompilerPolicy != content.ApprovedExperimentPolicyV2) || origin.Grant.ContentVersion != p.binding.ContentVersion || origin.Grant.ProjectionHash != p.binding.IngressContentHash {
		return EntryAdmission{}, ErrInconsistent
	}
	a, err := g.approved.content.ReadApprovedExperimentGrant(ctx, content.Scope{TenantID: p.scope.TenantID, PrincipalID: p.scope.PrincipalID, Region: p.scope.Region}, p.scope.InstanceID, p.scope.BranchID, origin.Grant.GrantID)
	if err != nil {
		return EntryAdmission{}, err
	}
	ph, he := canonicalHash(a.ProjectionJSON)
	if a.Grant != origin.Grant || a.DatabaseNow.IsZero() || !a.Grant.ExpiresAt.After(a.DatabaseNow) || he != nil || ph != p.binding.IngressContentHash {
		return EntryAdmission{}, ErrInconsistent
	}
	p.approved = &a
	p.authorizationExpiresAt = a.Grant.ExpiresAt
	return EntryAdmission{p}, nil
}

func (g *PrivatePlaytestGate) tailApprovedExperiment(ctx context.Context, p *entryAdmissionProof) (time.Time, error) {
	if g.approved == nil || g.approved.content == nil || g.approved.core == nil || p.approved == nil {
		return time.Time{}, ErrAuthority
	}
	if _, err := g.approved.core.authority(ctx, p.scope, false); err != nil {
		return time.Time{}, err
	}
	a, err := g.approved.content.ReadApprovedExperimentGrant(ctx, content.Scope{TenantID: p.scope.TenantID, PrincipalID: p.scope.PrincipalID, Region: p.scope.Region}, p.scope.InstanceID, p.scope.BranchID, p.approved.Grant.GrantID)
	if err != nil {
		return time.Time{}, err
	}
	ph, he := canonicalHash(a.ProjectionJSON)
	if a.Grant != p.approved.Grant || he != nil || ph != p.binding.IngressContentHash || a.DatabaseNow.IsZero() || !a.Grant.ExpiresAt.After(a.DatabaseNow) {
		return time.Time{}, ErrAuthority
	}
	return a.DatabaseNow, nil
}

func decodeApprovedExperimentPolicy(raw json.RawMessage) (string, error) {
	if len(raw) == 0 {
		return "", nil
	}
	var policy string
	if json.Unmarshal(raw, &policy) != nil || (policy != content.ApprovedExperimentPolicyV1 && policy != content.ApprovedExperimentPolicyV2) {
		return "", ErrInvalid
	}
	return policy, nil
}

func turnApprovedExperimentPolicy(c AcceptCommand) (string, error) {
	var q struct {
		Policy json.RawMessage `json:"approvedExperimentCompilerPolicy"`
	}
	if json.Unmarshal(c.RequestJSON, &q) != nil {
		return "", ErrInvalid
	}
	return decodeApprovedExperimentPolicy(q.Policy)
}

func (s *Service) preflightApprovedExperiment(entry EntryAdmission, declared string, intent world.Intent) error {
	p := entry.proof
	if p == nil || p.binding.Kind != "approved_experiment" {
		if declared != "" {
			return ErrInvalid
		}
		return nil
	}
	if p.gate != s.config.EntryGate || p.approved == nil || declared != p.approved.Grant.CompilerPolicy {
		return ErrInvalid
	}
	switch intent.Kind {
	case "say":
	case "choose", "use_item", "explore":
		if declared != content.ApprovedExperimentPolicyV2 {
			return approvedExperimentUnsupported("starter_intent")
		}
	default:
		return approvedExperimentUnsupported("starter_intent")
	}
	return nil
}

func entryContentDeadline(p *entryAdmissionProof) time.Time {
	if p == nil {
		return time.Time{}
	}
	if p.binding.Kind == "approved_experiment" && p.approved != nil {
		return p.approved.Grant.ExpiresAt
	}
	return p.grant.Metadata.ExpiresAt
}
