package facade

import (
	"context"
	"dreamecho.local/core/internal/content/domain"
	"dreamecho.local/core/internal/content/ports"
	"encoding/json"
)

type ApprovedExperimentPublication = domain.ApprovedExperimentPublication
type ApprovedExperimentCompiled = domain.ApprovedExperimentCompiled
type ApprovedExperimentGrant = domain.ApprovedExperimentGrant
type ApprovedExperimentGrantCommand = domain.ApprovedExperimentGrantCommand
type ApprovedExperimentAdmitted = domain.ApprovedExperimentAdmitted
type PublicationRehearsalProbeRequest = domain.PublicationRehearsalProbeRequest
type PublicationRehearsalProbeCommand = domain.PublicationRehearsalProbeCommand

const ApprovedExperimentPolicyV1 = domain.ApprovedExperimentPolicyV1
const ApprovedExperimentPolicyV2 = domain.ApprovedExperimentPolicyV2

type ApprovedExperimentProjectionV2 = domain.ApprovedExperimentProjectionV2

var CurrentApprovedExperimentViewV2 = domain.CurrentApprovedExperimentViewV2
var DecodeApprovedExperimentProjectionV2 = domain.DecodeApprovedExperimentProjectionV2

func (s *PublicationUGCService) experimentStore() (ports.ApprovedExperimentStore, error) {
	if s == nil || s.store == nil {
		return nil, ErrInvalid
	}
	st, ok := s.store.(ports.ApprovedExperimentStore)
	if !ok {
		return nil, ErrPublicationUGCUnavailable
	}
	return st, nil
}
func (s *PublicationUGCService) PrepareApprovedExperiment(ctx context.Context, scope Scope, actor PublicationUGCActor, author, pub, h string, requestedPolicy ...string) (ApprovedExperimentPublication, ApprovedExperimentCompiled, error) {
	st, e := s.experimentStore()
	if e != nil {
		return ApprovedExperimentPublication{}, ApprovedExperimentCompiled{}, e
	}
	if scope.Validate() != nil || !domain.TypedID(author, "principal") || !domain.TypedID(pub, "publication") || !domain.ValidHash(h) {
		return ApprovedExperimentPublication{}, ApprovedExperimentCompiled{}, ErrInvalid
	}
	p, e := st.ReadPublicationForExperiment(ctx, scope, actor, author, pub, h)
	if e != nil {
		return p, ApprovedExperimentCompiled{}, e
	}
	if len(requestedPolicy) > 2 || len(requestedPolicy) == 2 && (requestedPolicy[0] != domain.ApprovedExperimentPolicyV2 || requestedPolicy[1] != domain.ApprovedExperimentPolicyV1) {
		return p, ApprovedExperimentCompiled{}, ErrInvalid
	}
	if len(requestedPolicy) == 2 {
		var wrapper struct {
			Projection struct{ SchemaVersion string }
		}
		if json.Unmarshal(p.Preview, &wrapper) != nil {
			return p, ApprovedExperimentCompiled{}, ErrInvalid
		}
		if wrapper.Projection.SchemaVersion != "5" {
			requestedPolicy = []string{domain.ApprovedExperimentPolicyV1}
		}
	}
	if len(requestedPolicy) >= 1 && requestedPolicy[0] == domain.ApprovedExperimentPolicyV2 {
		compiler, ok := s.compiler.(interface {
			CompileApprovedExperimentV2(domain.ApprovedExperimentPublication) (domain.ApprovedExperimentCompiledV2, error)
		})
		if !ok {
			return p, ApprovedExperimentCompiled{}, ErrPublicationUGCUnavailable
		}
		v, e := compiler.CompileApprovedExperimentV2(p)
		return p, ApprovedExperimentCompiled{ProjectionJSON: v.ProjectionJSON, CompatibilityJSON: v.CompatibilityJSON, ProjectionHash: v.ProjectionHash, ContentVersion: v.ContentVersion, SceneID: v.EntrySceneID, CharacterIDs: v.AllCharacterIDs, InitialCharacterIDs: v.InitialCharacterIDs, CoverageJSON: v.CoverageJSON, CoverageHash: v.CoverageHash}, e
	}
	if len(requestedPolicy) == 1 && requestedPolicy[0] != domain.ApprovedExperimentPolicyV1 {
		return p, ApprovedExperimentCompiled{}, ErrInvalid
	}
	compiler, ok := s.compiler.(ports.ApprovedExperimentCompiler)
	if !ok {
		return p, ApprovedExperimentCompiled{}, ErrPublicationUGCUnavailable
	}
	c, e := compiler.CompileApprovedExperiment(p)
	return p, c, e
}
func (s *PublicationUGCService) CreateApprovedExperimentGrant(ctx context.Context, scope Scope, c ApprovedExperimentGrantCommand) (ApprovedExperimentAdmitted, error) {
	st, e := s.experimentStore()
	if e != nil {
		return ApprovedExperimentAdmitted{}, e
	}
	return st.CreateApprovedExperimentGrant(ctx, scope, c)
}
func (s *PublicationUGCService) ReadApprovedExperimentGrant(ctx context.Context, scope Scope, instance, branch, grant string) (ApprovedExperimentAdmitted, error) {
	st, e := s.experimentStore()
	if e != nil {
		return ApprovedExperimentAdmitted{}, e
	}
	return st.ReadApprovedExperimentGrant(ctx, scope, instance, branch, grant)
}
func (s *PublicationUGCService) RunPublicationRehearsalProbe(ctx context.Context, scope Scope, c PublicationRehearsalProbeCommand) (json.RawMessage, error) {
	st, e := s.experimentStore()
	if e != nil {
		return nil, e
	}
	return st.RunPublicationRehearsalProbe(ctx, scope, c)
}
func (s *PublicationUGCService) ReadPublicationRehearsalProbeOriginal(ctx context.Context, scope Scope, submission, key, fp string) (json.RawMessage, error) {
	st, e := s.experimentStore()
	if e != nil {
		return nil, e
	}
	return st.ReadPublicationRehearsalProbeOriginal(ctx, scope, submission, key, fp)
}
