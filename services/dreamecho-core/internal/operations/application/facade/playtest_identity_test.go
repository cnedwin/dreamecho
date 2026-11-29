package facade

import (
	"context"
	content "dreamecho.local/core/internal/content/application/facade"
	identity "dreamecho.local/core/internal/identity/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"errors"
	"strings"
	"testing"
	"time"
)

type playtestIdentityVerifier struct {
	scopes []Scope
	reject string
}

func (v *playtestIdentityVerifier) Verify(_ context.Context, s Scope, a domain.Authority) (domain.AuthorityEvidence, error) {
	v.scopes = append(v.scopes, s)
	if s.PrincipalID == v.reject {
		return domain.AuthorityEvidence{}, ErrAuthority
	}
	return domain.AuthorityEvidence{Generation: a.Generation, EvidenceHash: a.ProofHash, HistoryVerified: true}, nil
}
func playtestIdentityFixture() (Scope, identity.PlaytestPairWitness, domain.Authority) {
	id := func(kind, s string) string { return "de_" + kind + "_" + strings.Repeat(s, 26) }
	h := "sha256:" + strings.Repeat("a", 64)
	now := time.Date(2026, 10, 31, 7, 0, 0, 0, time.UTC)
	exp := now.Add(time.Hour)
	scope := Scope{TenantID: id("tenant", "0"), PrincipalID: id("principal", "1"), Region: "ap-southeast-1"}
	a := identity.PlaytestPairAssignment{TenantID: scope.TenantID, Region: scope.Region, AuthorPrincipalID: scope.PrincipalID, ViewerPrincipalID: id("principal", "2"), AuthorMembershipID: id("membership", "3"), ViewerMembershipID: id("membership", "4"), CoreLogin: "dreamecho_core_test", ConfigurationHash: h}
	makeW := func(principal, membership string) identity.PlaytestParticipantWitness {
		epoch, auth, gen := uint64(0), uint64(1), uint64(1)
		continuity, cluster, database, writer := "SAME_AUTHORITY_CONTINUOUS", "development-attached-primary", "12345", "fixture-writer"
		return identity.PlaytestParticipantWitness{Scope: identity.PlaytestScope{TenantID: scope.TenantID, PrincipalID: principal, Region: scope.Region}, AuthorPrincipalID: a.AuthorPrincipalID, ViewerPrincipalID: a.ViewerPrincipalID, ConfigurationHash: a.ConfigurationHash, CoreLogin: a.CoreLogin, ControlRevision: 1, SessionPresent: true, SessionActive: true, SessionEpoch: &epoch, AuthorizationVersion: &auth, MembershipPresent: true, MembershipID: &membership, MembershipAuthorizationVersion: &auth, MembershipValidUntil: &exp, AuthorityPresent: true, AuthorityGeneration: &gen, AuthorityReady: true, ContinuityClass: &continuity, ProofHash: &h, HistoryScopeHash: &h, DispatchBudgetScopeHash: &h, ProofExpiresAt: &exp, ClusterIdentity: &cluster, DatabaseIdentity: &database, WriterIdentity: &writer, OldWriterFenced: true, ObservedAt: now}
	}
	// The role type is a string alias; assign its two closed constants explicitly.
	author := makeW(a.AuthorPrincipalID, a.AuthorMembershipID)
	author.Role = "AUTHOR"
	viewer := makeW(a.ViewerPrincipalID, a.ViewerMembershipID)
	viewer.Role = "PLAYER"
	pair := identity.PlaytestPairWitness{Assignment: a, Author: author, Viewer: viewer, DatabaseNow: now}
	authority := domain.Authority{Generation: 1, ClusterIdentity: *author.ClusterIdentity, DatabaseIdentity: *author.DatabaseIdentity, WriterIdentity: *author.WriterIdentity, ContinuityClass: *author.ContinuityClass, ProofHash: h, HistoryScopeHash: h, DispatchBudgetScopeHash: h, ProofExpiresAt: exp, Ready: true, OldWriterFenced: true, Attachment: domain.Attachment{DatabaseName: "owned-fixture", DatabaseOID: 12345, PostmasterStartedAt: now.Add(-time.Hour)}}
	return scope, pair, authority
}

func TestPlaytestPairRequiresIndependentAuthorityForBothActualPrincipals(t *testing.T) {
	s, p, a := playtestIdentityFixture()
	verifier := &playtestIdentityVerifier{}
	b, e := verifyPlaytestPair(context.Background(), s, p, a, verifier)
	if e != nil {
		t.Fatal(e)
	}
	if len(verifier.scopes) != 2 || verifier.scopes[0].PrincipalID != p.Assignment.AuthorPrincipalID || verifier.scopes[1].PrincipalID != p.Assignment.ViewerPrincipalID || verifier.scopes[0].InstanceID != "" || verifier.scopes[1].BranchID != "" {
		t.Fatal("authority verification did not use both exact account scopes")
	}
	if b.Pairing.ViewerPrincipalID != p.Assignment.ViewerPrincipalID || b.Issuer.SessionEpoch != 0 || b.Viewer.ControlRevision != p.Viewer.ControlRevision || b.Validate() != nil {
		t.Fatal("binding lost actual witnesses")
	}
	verifier = &playtestIdentityVerifier{reject: p.Assignment.ViewerPrincipalID}
	if _, e = verifyPlaytestPair(context.Background(), s, p, a, verifier); !errors.Is(e, ErrAuthority) {
		t.Fatal("peer metadata was treated as external continuity proof")
	}
}

func TestPlaytestPairRejectsMismatchedOrExpiredMetadataBeforeGrant(t *testing.T) {
	for name, mutate := range map[string]func(*Scope, *identity.PlaytestPairWitness, *domain.Authority){
		"wrong peer role": func(_ *Scope, p *identity.PlaytestPairWitness, _ *domain.Authority) { p.Viewer.Role = "AUTHOR" },
		"foreign viewer": func(_ *Scope, p *identity.PlaytestPairWitness, _ *domain.Authority) {
			p.Viewer.Scope.PrincipalID = p.Author.Scope.PrincipalID
		},
		"wrong pair configuration": func(_ *Scope, p *identity.PlaytestPairWitness, _ *domain.Authority) {
			p.Viewer.ConfigurationHash = "sha256:" + strings.Repeat("b", 64)
		},
		"wrong pair login": func(_ *Scope, p *identity.PlaytestPairWitness, _ *domain.Authority) {
			p.Viewer.CoreLogin = "other_core"
		},
		"wrong membership": func(_ *Scope, p *identity.PlaytestPairWitness, _ *domain.Authority) {
			p.Assignment.ViewerMembershipID = p.Assignment.AuthorMembershipID
		},
		"expired at lock tail": func(_ *Scope, p *identity.PlaytestPairWitness, _ *domain.Authority) {
			p.DatabaseNow = *p.Viewer.MembershipValidUntil
		},
		"deleted peer": func(_ *Scope, p *identity.PlaytestPairWitness, _ *domain.Authority) {
			p.Viewer.SessionPresent = false
			p.Viewer.SessionEpoch = nil
		},
		"stale own witness": func(_ *Scope, _ *identity.PlaytestPairWitness, a *domain.Authority) { a.Generation++ },
		"foreign current principal": func(s *Scope, _ *identity.PlaytestPairWitness, _ *domain.Authority) {
			s.PrincipalID = "de_principal_" + strings.Repeat("9", 26)
		},
		"fabricated attachment": func(_ *Scope, _ *identity.PlaytestPairWitness, a *domain.Authority) { a.Attachment.InRecovery = true },
	} {
		t.Run(name, func(t *testing.T) {
			s, p, a := playtestIdentityFixture()
			mutate(&s, &p, &a)
			if _, e := verifyPlaytestPair(context.Background(), s, p, a, &playtestIdentityVerifier{}); e == nil {
				t.Fatal("invalid pair became a grant binding")
			}
		})
	}
}

func TestPlaytestPairDistinguishesActualIdentityDenialFromUnknownMetadata(t *testing.T) {
	s, p, a := playtestIdentityFixture()
	p.Viewer.SessionActive = false
	if _, e := verifyPlaytestPair(context.Background(), s, p, a, &playtestIdentityVerifier{}); !errors.Is(e, content.ErrPlaytestUnavailable) {
		t.Fatal("actual disabled participant was treated as missing external proof", e)
	}
	s, p, a = playtestIdentityFixture()
	p.Viewer.SessionEpoch = nil
	if _, e := verifyPlaytestPair(context.Background(), s, p, a, &playtestIdentityVerifier{}); !errors.Is(e, ErrAuthority) {
		t.Fatal("malformed present-parent snapshot was treated as known closed", e)
	}
	s, p, a = playtestIdentityFixture()
	p.Viewer.AuthorityPresent = false
	p.Viewer.ProofHash = nil
	if _, e := verifyPlaytestPair(context.Background(), s, p, a, &playtestIdentityVerifier{}); !errors.Is(e, ErrAuthority) {
		t.Fatal("missing continuity proof was treated as known inactive", e)
	}
}

func TestPlaytestLeaseDeadlineIncludesBothParticipantsKnownAuthorityExpiry(t *testing.T) {
	_, p, _ := playtestIdentityFixture()
	issuerDeadline := p.DatabaseNow.Add(2 * time.Second)
	p.Author.MembershipValidUntil = &issuerDeadline
	if got := playtestAuthorizationDeadline(p); !got.Equal(issuerDeadline) {
		t.Fatal("lease exceeded actual issuer membership deadline", got)
	}
	viewerProofDeadline := p.DatabaseNow.Add(time.Second)
	p.Viewer.ProofExpiresAt = &viewerProofDeadline
	if got := playtestAuthorizationDeadline(p); !got.Equal(viewerProofDeadline) {
		t.Fatal("lease exceeded actual viewer continuity deadline", got)
	}
	p.Viewer.ProofExpiresAt = nil
	if got := playtestAuthorizationDeadline(p); !got.IsZero() {
		t.Fatal("missing proof deadline was treated as an unlimited lease", got)
	}
}
