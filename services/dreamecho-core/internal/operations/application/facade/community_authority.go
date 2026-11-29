package facade

import (
	"context"
	community "dreamecho.local/core/internal/community/application/facade"
	"dreamecho.local/core/internal/operations/ports"
	"strings"
	"time"
)

// Same actual identity and independent attached-writer/history verifier as Core.
// No community table's ready flag, author capability or restored row is proof.
func (p *PublicCore) CommunityAuthority(ctx context.Context, a community.Actor, purpose string) error {
	if p == nil || p.config.Identity == nil || p.config.Coordinator == nil || !routingDependencyPresent(p.config.CommunityAuthority) {
		return community.ErrUnavailable
	}
	subject, role, ok := SubjectFromContext(ctx)
	if !ok || role != a.Role || subject.TenantID != a.TenantID || subject.PrincipalID != a.PrincipalID || subject.Region != a.Region || subject.SessionEpoch != a.SessionEpoch || subject.AuthorizationVersion != a.AuthorizationVersion || !subject.ExpiresAt.Equal(a.SubjectUntil) {
		return community.ErrUnavailable
	}
	if e := p.config.Identity.AuthorizeInTransaction(ctx, subject, role, time.Now()); e != nil {
		return e
	}
	if e := p.contentAuthority(ctx, PublicRequest{Subject: subject}, true); e != nil {
		return e
	}
	if role == "PLAYER" {
		if purpose != "player" {
			return community.ErrUnavailable
		}
		return nil
	}
	actor := ports.CommunityAuthoritySubject{TenantID: a.TenantID, PrincipalID: a.PrincipalID, Region: a.Region, SessionEpoch: a.SessionEpoch, AuthorizationVersion: a.AuthorizationVersion}
	if role == "OPERATOR" && strings.HasPrefix(purpose, "community_original:") {
		key := strings.TrimPrefix(purpose, "community_original:")
		if !community.ValidKey(key) {
			return community.ErrUnavailable
		}
		allowed, e := p.config.CommunityAuthority.CheckOriginal(ctx, actor, key)
		if e != nil {
			return e
		}
		if !allowed {
			return community.ErrUnavailable
		}
		return nil
	}
	if role != "OPERATOR" || purpose != "community_text_review" && purpose != "community_safety_reports" {
		return community.ErrUnavailable
	}
	allowed, e := p.config.CommunityAuthority.CheckPurpose(ctx, actor, purpose)
	if e != nil {
		return e
	}
	if !allowed {
		return community.ErrUnavailable
	}
	return nil
}
