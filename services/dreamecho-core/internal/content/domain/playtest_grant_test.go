package domain_test

import (
	"strings"
	"testing"
	"time"

	"dreamecho.local/core/internal/content/domain"
)

func TestPlaytestProtocolDomainWitnessCountersHaveIndependentSafeRanges(t *testing.T) {
	valid := domain.PlaytestParticipantWitness{ControlRevision: 1, SessionEpoch: 0, AuthorizationVersion: 1, AuthorityGeneration: 1}
	if valid.Validate() != nil {
		t.Fatal("session epoch0 must remain valid")
	}
	maximum := domain.PlaytestParticipantWitness{ControlRevision: domain.MaxRevision, SessionEpoch: domain.MaxRevision, AuthorizationVersion: domain.MaxRevision, AuthorityGeneration: domain.MaxRevision}
	if maximum.Validate() != nil {
		t.Fatal("safe integer maximum rejected")
	}
	for _, mutate := range []func(*domain.PlaytestParticipantWitness){
		func(w *domain.PlaytestParticipantWitness) { w.ControlRevision = 0 },
		func(w *domain.PlaytestParticipantWitness) { w.ControlRevision = domain.MaxRevision + 1 },
		func(w *domain.PlaytestParticipantWitness) { w.SessionEpoch = domain.MaxRevision + 1 },
		func(w *domain.PlaytestParticipantWitness) { w.AuthorizationVersion = 0 },
		func(w *domain.PlaytestParticipantWitness) { w.AuthorizationVersion = domain.MaxRevision + 1 },
		func(w *domain.PlaytestParticipantWitness) { w.AuthorityGeneration = 0 },
		func(w *domain.PlaytestParticipantWitness) { w.AuthorityGeneration = domain.MaxRevision + 1 },
	} {
		changed := valid
		mutate(&changed)
		if changed.Validate() == nil {
			t.Fatal("invalid independent witness counter accepted")
		}
	}
	owner := domain.PlaytestContentOwner{TenantID: "de_tenant_" + strings.Repeat("0", 26), PrincipalID: "de_principal_" + strings.Repeat("0", 26), Region: "local"}
	if owner.Validate() != nil {
		t.Fatal("typed owner rejected")
	}
	owner.Region = string([]byte{0xff})
	if owner.Validate() == nil {
		t.Fatal("invalid Unicode owner accepted")
	}
}

func TestPlaytestProtocolDomainLimitsAndExpiryRemainMetadataOnly(t *testing.T) {
	revision := domain.RevisionMetadata{PackageID: "de_package_" + strings.Repeat("0", 26), DraftID: "de_draft_" + strings.Repeat("0", 26), Revision: 1, ContentHash: "sha256:" + strings.Repeat("a", 64), Locale: "en-US"}
	revision.ETag = domain.RevisionETag(revision)
	v := domain.PlaytestVersionMetadata{WorldVersionID: "de_worldversion_" + strings.Repeat("0", 26), ContentRevision: revision, CompilerPolicy: domain.PlaytestProjectionPolicy, ProjectionHash: revision.ContentHash, CastHash: revision.ContentHash, CapabilityHash: revision.ContentHash, ContentVersion: revision.ContentHash}
	created := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
	m := domain.PlaytestGrantMetadata{GrantID: "de_playtestgrant_" + strings.Repeat("0", 26), ViewerBindingHash: revision.ContentHash, Version: v, CreatedAt: created, ExpiresAt: created.Add(600 * time.Second), Limits: domain.FixedPlaytestLimits()}
	if m.Validate() != nil {
		t.Fatal("past immutable metadata should remain mathematically inspectable")
	}
	for _, mutate := range []func(*domain.PlaytestGrantMetadata){
		func(x *domain.PlaytestGrantMetadata) { x.Limits.MaxAcceptedTurns = 17 },
		func(x *domain.PlaytestGrantMetadata) { x.Limits.MaxRootBranches = 2 },
		func(x *domain.PlaytestGrantMetadata) { x.ExpiresAt = x.ExpiresAt.Add(-time.Nanosecond) },
		func(x *domain.PlaytestGrantMetadata) {
			x.Version.ContentRevision.ETag = `W/` + x.Version.ContentRevision.ETag
		},
		func(x *domain.PlaytestGrantMetadata) { x.Version.CompilerPolicy = "unknown" },
	} {
		changed := m
		mutate(&changed)
		if changed.Validate() == nil {
			t.Fatal("invalid immutable metadata accepted")
		}
	}
}
