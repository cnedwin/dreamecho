package facade

import (
	"testing"

	content "dreamecho.local/core/internal/content/application/facade"
	world "dreamecho.local/core/internal/world/application/facade"
)

// These pure admission-classification checks supplement the actual PostgreSQL
// certificate/permission tests; they do not simulate database authorization.
func TestCommittedExperienceEntryRequiresExactGateAndGrant(t *testing.T) {
	scope := Scope{TenantID: "tenant", PrincipalID: "player", Region: "test", InstanceID: "world", BranchID: "branch"}
	gate := &PrivatePlaytestGate{}
	s := &Service{config: Config{EntryGate: gate}}
	valid := func() EntryAdmission {
		return EntryAdmission{proof: &entryAdmissionProof{gate: gate, scope: scope,
			binding:  world.EntryBinding{Kind: "approved_experiment", ContentVersion: "content", IngressContentHash: "projection"},
			approved: &content.ApprovedExperimentAdmitted{Grant: content.ApprovedExperimentGrant{CompilerPolicy: content.ApprovedExperimentPolicyV2, ViewerPrincipalID: scope.PrincipalID, ContentVersion: "content", ProjectionHash: "projection"}},
		}}
	}
	for _, tc := range []struct {
		name string
		edit func(*entryAdmissionProof)
	}{
		{"missing gate", func(p *entryAdmissionProof) { p.gate = nil }},
		{"foreign gate", func(p *entryAdmissionProof) { p.gate = &PrivatePlaytestGate{} }},
		{"foreign scope", func(p *entryAdmissionProof) { p.scope.BranchID = "other" }},
		{"missing approved grant", func(p *entryAdmissionProof) { p.approved = nil }},
		{"legacy approved policy", func(p *entryAdmissionProof) { p.approved.Grant.CompilerPolicy = content.ApprovedExperimentPolicyV1 }},
		{"foreign viewer", func(p *entryAdmissionProof) { p.approved.Grant.ViewerPrincipalID = "other" }},
		{"changed content version", func(p *entryAdmissionProof) { p.binding.ContentVersion = "other" }},
		{"changed projection", func(p *entryAdmissionProof) { p.binding.IngressContentHash = "other" }},
		{"unsupported binding", func(p *entryAdmissionProof) { p.binding.Kind = "development_fixture" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entry := valid()
			tc.edit(entry.proof)
			if s.committedExperienceEntrySupported(scope, entry) {
				t.Fatal("unsupported or foreign admission enabled committed learning")
			}
		})
	}
	if !s.committedExperienceEntrySupported(scope, valid()) || s.committedExperienceEntrySupported(scope, EntryAdmission{}) || (*Service)(nil).committedExperienceEntrySupported(scope, valid()) {
		t.Fatal("approved admission classification")
	}
	private := valid()
	private.proof.approved = nil
	private.proof.binding.Kind = "private_playtest"
	private.proof.grant.Metadata.Version.CompilerPolicy = "dreamecho.private_playtest.public_projection.v5"
	if !s.committedExperienceEntrySupported(scope, private) {
		t.Fatal("actual-gate privateV5 no longer supported")
	}
	private.proof.grant.Metadata.Version.CompilerPolicy = "dreamecho.private_playtest.public_projection.v4"
	if s.committedExperienceEntrySupported(scope, private) {
		t.Fatal("legacy private policy entered the new path")
	}
}
