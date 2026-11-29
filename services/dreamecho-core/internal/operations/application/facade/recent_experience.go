package facade

import (
	"context"
	content "dreamecho.local/core/internal/content/application/facade"
	memory "dreamecho.local/core/internal/memory/application/facade"
)

// The admission must come from this Core's actual gate. A version flag alone
// cannot authorize first acquisition or place certificates in the durable queue.
func (s *Service) committedExperienceEntrySupported(scope Scope, entry EntryAdmission) bool {
	p := entry.proof
	if s == nil || p == nil || p.scope != scope || p.gate == nil || p.gate != s.config.EntryGate {
		return false
	}
	switch p.binding.Kind {
	case "private_playtest":
		return p.grant.Metadata.Version.CompilerPolicy == "dreamecho.private_playtest.public_projection.v5"
	case "approved_experiment":
		return p.approved != nil && p.approved.Grant.CompilerPolicy == content.ApprovedExperimentPolicyV2 &&
			p.approved.Grant.ViewerPrincipalID == scope.PrincipalID &&
			p.approved.Grant.ContentVersion == p.binding.ContentVersion &&
			p.approved.Grant.ProjectionHash == p.binding.IngressContentHash
	default:
		return false
	}
}

// Legacy fixtures and older compiler policies retain their existing path.
// SQL independently closes the same-Tx certificate and current authorization.
func (s *Service) admitCommittedRecentExperiences(ctx context.Context, scope Scope, entry EntryAdmission, certificates []memory.CommittedExperienceCertificate) ([]memory.RecentExperienceResult, error) {
	if !s.committedExperienceEntrySupported(scope, entry) {
		return nil, nil
	}
	if s == nil || s.config.Memory == nil || len(certificates) > 64 {
		return nil, ErrInvalid
	}
	results := make([]memory.RecentExperienceResult, 0, len(certificates))
	for _, c := range certificates {
		result, err := s.config.Memory.AdmitCommittedRecentExperience(ctx, memoryScope(scope), c.ObserverID, c)
		if err != nil {
			return nil, err
		}
		results = append(results, result)
	}
	return results, nil
}
