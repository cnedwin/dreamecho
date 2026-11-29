package domain

import (
	"errors"
	"regexp"
	"time"
)

var ErrPlaytestUnavailable = errors.New("playtest identity continuity unavailable")
var ErrPlaytestConflict = errors.New("playtest witness already initialized")
var playtestHash = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
var playtestMembership = regexp.MustCompile(`^de_membership_[0-9a-hjkmnp-tv-z]{26}$`)

type PlaytestScope struct{ TenantID, PrincipalID, Region string }

func (s PlaytestScope) Validate() error {
	if !tenantPattern.MatchString(s.TenantID) || !principalPattern.MatchString(s.PrincipalID) || !regionPattern.MatchString(s.Region) {
		return ErrUnauthorized
	}
	return nil
}
func ValidPlaytestHash(value string) bool { return playtestHash.MatchString(value) }

type PlaytestPairAssignment struct {
	TenantID, Region, AuthorPrincipalID, ViewerPrincipalID               string
	AuthorMembershipID, ViewerMembershipID, CoreLogin, ConfigurationHash string
}

func (a PlaytestPairAssignment) RoleFor(s PlaytestScope) (Role, error) {
	if a.TenantID != s.TenantID || a.Region != s.Region {
		return "", ErrUnauthorized
	}
	if s.PrincipalID == a.AuthorPrincipalID {
		return Author, nil
	}
	if s.PrincipalID == a.ViewerPrincipalID {
		return Player, nil
	}
	return "", ErrUnauthorized
}

type PlaytestParticipantWitness struct {
	Scope                                                                 PlaytestScope
	Role                                                                  Role
	AuthorPrincipalID, ViewerPrincipalID, ConfigurationHash, CoreLogin    string
	ControlRevision                                                       uint64
	SessionPresent, SessionActive                                         bool
	SessionEpoch, AuthorizationVersion                                    *uint64
	MembershipPresent                                                     bool
	MembershipID                                                          *string
	MembershipAuthorizationVersion                                        *uint64
	MembershipValidUntil                                                  *time.Time
	AuthorityPresent                                                      bool
	AuthorityGeneration                                                   *uint64
	AuthorityReady                                                        bool
	ContinuityClass, ProofHash, HistoryScopeHash, DispatchBudgetScopeHash *string
	ProofExpiresAt                                                        *time.Time
	ClusterIdentity, DatabaseIdentity, WriterIdentity                     *string
	OldWriterFenced                                                       bool
	ObservedAt                                                            time.Time
}

func (w PlaytestParticipantWitness) ValidateAt(now time.Time) error {
	if w.Scope.Validate() != nil || w.ControlRevision < 1 || w.ControlRevision > 9007199254740991 || now.IsZero() || !w.SessionPresent || !w.SessionActive || w.SessionEpoch == nil || w.AuthorizationVersion == nil || !w.MembershipPresent || w.MembershipID == nil || w.MembershipAuthorizationVersion == nil || *w.AuthorizationVersion != *w.MembershipAuthorizationVersion || w.MembershipValidUntil == nil || !w.MembershipValidUntil.After(now) {
		return ErrUnauthorized
	}
	if !principalPattern.MatchString(w.AuthorPrincipalID) || !principalPattern.MatchString(w.ViewerPrincipalID) || w.AuthorPrincipalID == w.ViewerPrincipalID ||
		(w.Role != Author && w.Role != Player) || (w.Role == Author && w.Scope.PrincipalID != w.AuthorPrincipalID) || (w.Role == Player && w.Scope.PrincipalID != w.ViewerPrincipalID) ||
		*w.SessionEpoch > 9007199254740991 || *w.AuthorizationVersion < 1 || *w.AuthorizationVersion > 9007199254740991 || *w.MembershipAuthorizationVersion < 1 || *w.MembershipAuthorizationVersion > 9007199254740991 || !playtestMembership.MatchString(*w.MembershipID) {
		return ErrUnauthorized
	}
	if !w.AuthorityPresent || w.AuthorityGeneration == nil || !w.AuthorityReady || !w.OldWriterFenced || w.ContinuityClass == nil || *w.ContinuityClass == "RECOVERED_HISTORY_UNPROVEN" || w.ProofHash == nil || w.HistoryScopeHash == nil || w.DispatchBudgetScopeHash == nil || w.ProofExpiresAt == nil || !w.ProofExpiresAt.After(now) || w.ClusterIdentity == nil || w.DatabaseIdentity == nil || w.WriterIdentity == nil {
		return ErrPlaytestUnavailable
	}
	// These are shape/identity checks of real metadata, not verification of the
	// independent authority history or attachment proof supplied by Core.
	if !ValidPlaytestHash(w.ConfigurationHash) || *w.AuthorityGeneration < 1 || *w.AuthorityGeneration > 9007199254740991 ||
		(*w.ContinuityClass != "SAME_AUTHORITY_CONTINUOUS" && *w.ContinuityClass != "NEW_AUTHORITY_PRESERVED") ||
		!ValidPlaytestHash(*w.ProofHash) || !ValidPlaytestHash(*w.HistoryScopeHash) || !ValidPlaytestHash(*w.DispatchBudgetScopeHash) {
		return ErrPlaytestUnavailable
	}
	return nil
}

type PlaytestPairWitness struct {
	Assignment     PlaytestPairAssignment
	Author, Viewer PlaytestParticipantWitness
	DatabaseNow    time.Time
}
