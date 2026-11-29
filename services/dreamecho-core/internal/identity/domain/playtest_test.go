package domain_test

import (
	"dreamecho.local/core/internal/identity/domain"
	"strings"
	"testing"
	"time"
)

func playtestValue[T any](v T) *T { return &v }
func validPlaytestWitness(now time.Time) domain.PlaytestParticipantWitness {
	author := "de_principal_" + strings.Repeat("a", 26)
	viewer := "de_principal_" + strings.Repeat("b", 26)
	hash := "sha256:" + strings.Repeat("a", 64)
	return domain.PlaytestParticipantWitness{Scope: domain.PlaytestScope{TenantID: "de_tenant_" + strings.Repeat("a", 26), PrincipalID: author, Region: "playtest-unit"}, Role: domain.Author, AuthorPrincipalID: author, ViewerPrincipalID: viewer, ConfigurationHash: hash, CoreLogin: "dreamecho_unit_login", ControlRevision: 1, SessionPresent: true, SessionActive: true, SessionEpoch: playtestValue(uint64(0)), AuthorizationVersion: playtestValue(uint64(1)), MembershipPresent: true, MembershipID: playtestValue("de_membership_" + strings.Repeat("a", 26)), MembershipAuthorizationVersion: playtestValue(uint64(1)), MembershipValidUntil: playtestValue(now.Add(time.Minute)), AuthorityPresent: true, AuthorityGeneration: playtestValue(uint64(1)), AuthorityReady: true, ContinuityClass: playtestValue("SAME_AUTHORITY_CONTINUOUS"), ProofHash: playtestValue(hash), HistoryScopeHash: playtestValue(hash), DispatchBudgetScopeHash: playtestValue(hash), ProofExpiresAt: playtestValue(now.Add(time.Minute)), ClusterIdentity: playtestValue("fixture-cluster"), DatabaseIdentity: playtestValue("12345"), WriterIdentity: playtestValue("fixture-writer"), OldWriterFenced: true, ObservedAt: now}
}

func TestPlaytestWitnessMetadataRejectsForgedBindingsCountersAndDigests(t *testing.T) {
	now := time.Now().UTC()
	cases := map[string]func(*domain.PlaytestParticipantWitness){
		"zero_authority_generation": func(w *domain.PlaytestParticipantWitness) { w.AuthorityGeneration = playtestValue(uint64(0)) },
		"unsafe_authority_generation": func(w *domain.PlaytestParticipantWitness) {
			w.AuthorityGeneration = playtestValue(uint64(9007199254740992))
		},
		"zero_authorization_version": func(w *domain.PlaytestParticipantWitness) {
			w.AuthorizationVersion = playtestValue(uint64(0))
			w.MembershipAuthorizationVersion = playtestValue(uint64(0))
		},
		"unsafe_authorization_version": func(w *domain.PlaytestParticipantWitness) {
			w.AuthorizationVersion = playtestValue(uint64(9007199254740992))
			w.MembershipAuthorizationVersion = playtestValue(uint64(9007199254740992))
		},
		"unsafe_session_epoch":          func(w *domain.PlaytestParticipantWitness) { w.SessionEpoch = playtestValue(uint64(9007199254740992)) },
		"unsupported_participant_role":  func(w *domain.PlaytestParticipantWitness) { w.Role = domain.Operator },
		"role_does_not_match_principal": func(w *domain.PlaytestParticipantWitness) { w.Role = domain.Player },
		"pair_aliases_one_principal":    func(w *domain.PlaytestParticipantWitness) { w.ViewerPrincipalID = w.AuthorPrincipalID },
		"bad_pair_identity": func(w *domain.PlaytestParticipantWitness) {
			w.ViewerPrincipalID = "de_package_" + strings.Repeat("b", 26)
		},
		"bad_configuration_digest": func(w *domain.PlaytestParticipantWitness) { w.ConfigurationHash = "not-a-hash" },
		"bad_proof_digest":         func(w *domain.PlaytestParticipantWitness) { w.ProofHash = playtestValue("invalid") },
		"bad_history_digest":       func(w *domain.PlaytestParticipantWitness) { w.HistoryScopeHash = playtestValue("invalid") },
		"bad_dispatch_digest":      func(w *domain.PlaytestParticipantWitness) { w.DispatchBudgetScopeHash = playtestValue("invalid") },
		"bad_membership_identity":  func(w *domain.PlaytestParticipantWitness) { w.MembershipID = playtestValue(w.AuthorPrincipalID) },
		"unknown_continuity_class": func(w *domain.PlaytestParticipantWitness) { w.ContinuityClass = playtestValue("UNKNOWN") },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			w := validPlaytestWitness(now)
			mutate(&w)
			if e := w.ValidateAt(now); e == nil {
				t.Fatal("forged metadata passed validation")
			}
		})
	}
}

func TestPlaytestWitnessMetadataAllowsZeroEpochAndMaximumSafeCounters(t *testing.T) {
	now := time.Now().UTC()
	w := validPlaytestWitness(now)
	if e := w.ValidateAt(now); e != nil {
		t.Fatal("real zero session epoch is allowed", e)
	}
	w.ControlRevision = 9007199254740991
	w.SessionEpoch = playtestValue(uint64(9007199254740991))
	w.AuthorizationVersion = playtestValue(uint64(9007199254740991))
	w.MembershipAuthorizationVersion = playtestValue(uint64(9007199254740991))
	w.AuthorityGeneration = playtestValue(uint64(9007199254740991))
	w.Role = domain.Player
	w.Scope.PrincipalID = w.ViewerPrincipalID
	w.ContinuityClass = playtestValue("NEW_AUTHORITY_PRESERVED")
	if e := w.ValidateAt(now); e != nil {
		t.Fatal("valid boundary metadata was rejected", e)
	}
}
