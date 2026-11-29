package domain

import (
	"strings"
	"testing"
)

func generationActorFixture() GenerationSourceActor {
	return GenerationSourceActor{Scope: Scope{TenantID: "de_tenant_" + strings.Repeat("0", 26), PrincipalID: "de_principal_" + strings.Repeat("0", 26), Region: "generation-test"}, Purpose: "input_intake", AuthorizationVersion: 1, SubjectExpiresAt: "2026-11-02T00:00:00.123456789Z"}
}
func TestGenerationSourceActorSeparatesAuthorAndActualWorker(t *testing.T) {
	actor := generationActorFixture()
	if actor.Validate() != nil {
		t.Fatal("valid author rejected")
	}
	worker := GenerationWorkerWitness{OperationID: "de_perfop_" + strings.Repeat("0", 26), ServiceLogin: "dreamecho_generation_worker", WorkerID: "de_worker_" + strings.Repeat("0", 26), AssignmentID: "de_assignment_" + strings.Repeat("0", 26), WriterID: "de_writer_" + strings.Repeat("0", 26), Fence: 1, ControlVersion: 1, AuthorityGeneration: 1, AuthorityEvidenceHash: "sha256:" + strings.Repeat("a", 64)}
	actor.Worker = &worker
	if actor.Validate() == nil {
		t.Fatal("author substituted worker proof")
	}
	actor.Purpose = "result_prepare"
	if actor.Validate() == nil {
		t.Fatal("worker kept live user session dependency")
	}
	actor.AuthorizationVersion = 0
	actor.SubjectExpiresAt = ""
	if actor.Validate() != nil {
		t.Fatal("valid independent worker rejected")
	}
	actor.Purpose = "worker_reference"
	if actor.Validate() != nil {
		t.Fatal("explicit governed reference purpose rejected")
	}
	actor.Worker.Fence = 0
	if actor.Validate() == nil {
		t.Fatal("worker without actual fence admitted")
	}
}
func TestGenerationSourceAuthorExpiryMustBeExactTrustedUTC(t *testing.T) {
	for _, bad := range []string{"", "2026-11-02T00:00:00+00:00", "2026-11-02T00:00:00Z\n", "2026-11-02T00:00:00.1234567890Z", "2026-11-02"} {
		a := generationActorFixture()
		a.SubjectExpiresAt = bad
		if a.Validate() == nil {
			t.Fatalf("invalid UTC actor expiry %q accepted", bad)
		}
	}
}
func TestGenerationSourceDependencyUnionAndWholeBudget(t *testing.T) {
	ref := GenerationSourceReference{OwnerScopeHash: "sha256:" + strings.Repeat("a", 64), SourceID: "de_gensource_" + strings.Repeat("0", 26), SourceRevision: 1, ContentHash: "sha256:" + strings.Repeat("b", 64)}
	valid := GenerationDependencyReference{Kind: "generation_source", Source: &ref}
	if ValidateGenerationDependencies([]GenerationDependencyReference{valid}) != nil {
		t.Fatal("valid ref rejected")
	}
	invalid := valid
	invalid.PackageID = "de_package_" + strings.Repeat("0", 26)
	if ValidateGenerationDependencies([]GenerationDependencyReference{invalid}) == nil {
		t.Fatal("cross-kind hidden target admitted")
	}
	if ValidateGenerationDependencies([]GenerationDependencyReference{valid, valid}) == nil {
		t.Fatal("duplicate dependency admitted")
	}
	if ValidateGenerationDependencies(nil) == nil {
		t.Fatal("missing explicit dependency list admitted")
	}
	if ValidateGenerationDependencies(make([]GenerationDependencyReference, 18)) == nil {
		t.Fatal("dependency budget truncated")
	}
}
