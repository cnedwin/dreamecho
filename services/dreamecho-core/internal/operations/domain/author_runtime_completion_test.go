package domain

import (
	"strings"
	"testing"
	"time"
)

func TestAuthorRuntimeCompletionStageRejectsIncompleteLeaseMetadata(t *testing.T) {
	stage := AuthorRuntimeCompletionStage{Lease: AuthorExecutionLease{AuthorExecutionLocator: AuthorExecutionLocator{Scope: Scope{TenantID: "de_tenant_" + strings.Repeat("0", 26), PrincipalID: "de_principal_" + strings.Repeat("1", 26), Region: "test"}, TaskID: "de_job_" + strings.Repeat("2", 26), OperationID: "de_perfop_" + strings.Repeat("3", 26)}, ServiceKey: "owned_author", ServiceVersion: 1, ServiceAuthorizationVersion: 1, RunnerID: "de_worker_" + strings.Repeat("4", 26), ClaimID: "de_claim_" + strings.Repeat("5", 26), LeaseEpoch: 1, TaskVersion: 2, LeaseUntil: time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC), AuthorityGeneration: 1, AuthorityIdentityHash: "sha256:" + strings.Repeat("a", 64)}, RequestHash: "sha256:" + strings.Repeat("b", 64), CandidateHash: "sha256:" + strings.Repeat("c", 64)}
	if stage.Validate() != nil {
		t.Fatal("complete metadata rejected")
	}
	cases := map[string]func(*AuthorRuntimeCompletionStage){"service": func(v *AuthorRuntimeCompletionStage) { v.Lease.ServiceKey = "" }, "service_version": func(v *AuthorRuntimeCompletionStage) { v.Lease.ServiceVersion = 0 }, "authorization_version": func(v *AuthorRuntimeCompletionStage) { v.Lease.ServiceAuthorizationVersion = 0 }, "runner": func(v *AuthorRuntimeCompletionStage) { v.Lease.RunnerID = "" }, "claim": func(v *AuthorRuntimeCompletionStage) { v.Lease.ClaimID = "" }, "authority_generation": func(v *AuthorRuntimeCompletionStage) { v.Lease.AuthorityGeneration = 0 }, "authority_identity": func(v *AuthorRuntimeCompletionStage) { v.Lease.AuthorityIdentityHash = "" }}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			bad := stage
			mutate(&bad)
			if bad.Validate() == nil {
				t.Fatal("incomplete lease accepted")
			}
		})
	}
}
