package facade

import (
	"context"
	content "dreamecho.local/core/internal/content/application/facade"
	identity "dreamecho.local/core/internal/identity/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	"errors"
	"time"
)

// Identity supplies actual nullable participant metadata. Only the independent
// authority verifier can establish continuity for either principal.
func verifyPlaytestPair(ctx context.Context, current Scope, pair identity.PlaytestPairWitness, own domain.Authority, verifier ports.AuthorityVerifier) (content.PlaytestViewerBinding, error) {
	invalid := func() (content.PlaytestViewerBinding, error) { return content.PlaytestViewerBinding{}, ErrAuthority }
	a := pair.Assignment
	if verifier == nil || pair.DatabaseNow.IsZero() || a.TenantID != current.TenantID || a.Region != current.Region || a.AuthorPrincipalID == a.ViewerPrincipalID || (current.PrincipalID != a.AuthorPrincipalID && current.PrincipalID != a.ViewerPrincipalID) || own.Attachment.InRecovery || own.Attachment.DatabaseName == "" || own.Attachment.DatabaseOID == 0 || own.Attachment.PostmasterStartedAt.IsZero() {
		return invalid()
	}
	pairing := content.PlaytestPairingBinding{TenantID: a.TenantID, Region: a.Region, IssuerPrincipalID: a.AuthorPrincipalID, ViewerPrincipalID: a.ViewerPrincipalID, PairingConfigurationHash: a.ConfigurationHash, CoreLogin: a.CoreLogin, IssuerMembershipID: a.AuthorMembershipID, ViewerMembershipID: a.ViewerMembershipID}
	if pairing.Validate() != nil {
		return invalid()
	}
	ws := []identity.PlaytestParticipantWitness{pair.Author, pair.Viewer}
	for index, w := range ws {
		principal, role, membership := a.AuthorPrincipalID, "AUTHOR", a.AuthorMembershipID
		if index == 1 {
			principal, role, membership = a.ViewerPrincipalID, "PLAYER", a.ViewerMembershipID
		}
		if w.Scope.TenantID != a.TenantID || w.Scope.Region != a.Region || w.Scope.PrincipalID != principal || string(w.Role) != role || w.AuthorPrincipalID != a.AuthorPrincipalID || w.ViewerPrincipalID != a.ViewerPrincipalID || w.ConfigurationHash != a.ConfigurationHash || w.CoreLogin != a.CoreLogin || (w.MembershipID != nil && *w.MembershipID != membership) {
			return invalid()
		}
		if e := playtestIdentityState(w, pair.DatabaseNow); e != nil {
			return content.PlaytestViewerBinding{}, e
		}
		if w.ValidateAt(pair.DatabaseNow) != nil {
			return invalid()
		}
		authority := domain.Authority{Generation: *w.AuthorityGeneration, ClusterIdentity: *w.ClusterIdentity, DatabaseIdentity: *w.DatabaseIdentity, WriterIdentity: *w.WriterIdentity, ContinuityClass: *w.ContinuityClass, ProofHash: *w.ProofHash, HistoryScopeHash: *w.HistoryScopeHash, DispatchBudgetScopeHash: *w.DispatchBudgetScopeHash, ProofExpiresAt: *w.ProofExpiresAt, OldWriterFenced: w.OldWriterFenced, Ready: w.AuthorityReady, Attachment: own.Attachment}
		if principal == current.PrincipalID && !samePlaytestAuthority(own, authority) {
			return invalid()
		}
		evidence, e := verifier.Verify(ctx, Scope{TenantID: a.TenantID, PrincipalID: principal, Region: a.Region}, authority)
		if e != nil || evidence.Generation != authority.Generation || !evidence.HistoryVerified || evidence.EvidenceHash == "" {
			return invalid()
		}
	}
	stamps := func(w identity.PlaytestParticipantWitness) content.PlaytestParticipantWitness {
		return content.PlaytestParticipantWitness{ControlRevision: w.ControlRevision, SessionEpoch: *w.SessionEpoch, AuthorizationVersion: *w.AuthorizationVersion, AuthorityGeneration: *w.AuthorityGeneration}
	}
	b := content.PlaytestViewerBinding{Pairing: content.PlaytestPairingBinding{TenantID: a.TenantID, Region: a.Region, IssuerPrincipalID: a.AuthorPrincipalID, ViewerPrincipalID: a.ViewerPrincipalID, PairingConfigurationHash: a.ConfigurationHash, CoreLogin: a.CoreLogin, IssuerMembershipID: a.AuthorMembershipID, ViewerMembershipID: a.ViewerMembershipID}, Issuer: stamps(pair.Author), Viewer: stamps(pair.Viewer)}
	if b.Validate() != nil {
		return invalid()
	}
	return b, nil
}

// Nullable fields must first be a coherent actual parent snapshot. Malformed
// metadata is unknown; only an explicit Identity denial is a known closed gate.
func playtestIdentityState(w identity.PlaytestParticipantWitness, now time.Time) error {
	const maximum uint64 = 9007199254740991
	if w.Scope.Validate() != nil || w.ControlRevision == 0 || w.ControlRevision > maximum || now.IsZero() {
		return ErrAuthority
	}
	if w.SessionPresent {
		if w.SessionEpoch == nil || w.AuthorizationVersion == nil {
			return ErrAuthority
		}
	} else if w.SessionActive || w.SessionEpoch != nil || w.AuthorizationVersion != nil {
		return ErrAuthority
	}
	if w.MembershipPresent {
		if w.MembershipID == nil || w.MembershipAuthorizationVersion == nil || w.MembershipValidUntil == nil {
			return ErrAuthority
		}
	} else if w.MembershipID != nil || w.MembershipAuthorizationVersion != nil || w.MembershipValidUntil != nil {
		return ErrAuthority
	}
	if (w.SessionEpoch != nil && *w.SessionEpoch > maximum) || (w.AuthorizationVersion != nil && (*w.AuthorizationVersion == 0 || *w.AuthorizationVersion > maximum)) || (w.MembershipAuthorizationVersion != nil && (*w.MembershipAuthorizationVersion == 0 || *w.MembershipAuthorizationVersion > maximum)) {
		return ErrAuthority
	}
	if !w.SessionPresent || !w.SessionActive || !w.MembershipPresent {
		return content.ErrPlaytestUnavailable
	}
	if *w.AuthorizationVersion != *w.MembershipAuthorizationVersion || !w.MembershipValidUntil.After(now) {
		return content.ErrPlaytestUnavailable
	}
	return nil
}

func samePlaytestAuthority(a, b domain.Authority) bool {
	return a.Generation == b.Generation && a.ClusterIdentity == b.ClusterIdentity && a.DatabaseIdentity == b.DatabaseIdentity && a.WriterIdentity == b.WriterIdentity && a.ContinuityClass == b.ContinuityClass && a.ProofHash == b.ProofHash && a.HistoryScopeHash == b.HistoryScopeHash && a.DispatchBudgetScopeHash == b.DispatchBudgetScopeHash && a.ProofExpiresAt.Equal(b.ProofExpiresAt) && a.OldWriterFenced == b.OldWriterFenced && a.Ready == b.Ready
}

func (s *Service) playtestPair(ctx context.Context, current Scope, ids *identity.Service) (content.PlaytestViewerBinding, identity.PlaytestPairWitness, error) {
	if s == nil || s.config.Store == nil || s.config.Authority == nil || ids == nil {
		return content.PlaytestViewerBinding{}, identity.PlaytestPairWitness{}, ErrAuthority
	}
	return readPlaytestPair(ctx, current, ids, s.config.Store, s.config.Authority)
}

func readPlaytestPair(ctx context.Context, current Scope, ids *identity.Service, store ports.Store, verifier ports.AuthorityVerifier) (content.PlaytestViewerBinding, identity.PlaytestPairWitness, error) {
	if ids == nil || store == nil || verifier == nil {
		return content.PlaytestViewerBinding{}, identity.PlaytestPairWitness{}, ErrAuthority
	}
	account := identity.PlaytestScope{TenantID: current.TenantID, PrincipalID: current.PrincipalID, Region: current.Region}
	if e := ids.LockPlaytestReadBarrier(ctx, account); e != nil {
		return content.PlaytestViewerBinding{}, identity.PlaytestPairWitness{}, e
	}
	own, e := store.Authority(ctx, current, true)
	if e != nil {
		if errors.Is(e, ErrNotFound) {
			e = ErrAuthority
		}
		return content.PlaytestViewerBinding{}, identity.PlaytestPairWitness{}, e
	}
	pair, e := ids.ReadPlaytestPair(ctx, account)
	if e != nil {
		return content.PlaytestViewerBinding{}, identity.PlaytestPairWitness{}, e
	}
	binding, e := verifyPlaytestPair(ctx, current, pair, own, verifier)
	return binding, pair, e
}
