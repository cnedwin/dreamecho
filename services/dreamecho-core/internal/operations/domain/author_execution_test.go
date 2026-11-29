package domain

import (
	"strings"
	"testing"
	"time"
)

func authorExecutionTestRegistration() AuthorExecutionServiceRegistration {
	return AuthorExecutionServiceRegistration{ServiceKey: "local_author_fixture", Region: "test", ExecutionLogin: "dreamecho_author_exec", DiscoveryLogin: "dreamecho_author_discovery", WorkerID: "de_worker_" + strings.Repeat("0", 26), WriterID: "de_writer_" + strings.Repeat("0", 26), AuthorityIdentityHash: "sha256:" + strings.Repeat("d", 64), Version: 1, AuthorizationVersion: 1, Active: true, ExecutionKind: "synthetic_fixture", HandlerKey: "local_author_v1", HandlerVersion: "sha256:" + strings.Repeat("a", 64), RecipeVersion: "sha256:" + strings.Repeat("b", 64), ConfigurationHash: "sha256:" + strings.Repeat("c", 64), CanonicalConfigurationJSON: []byte(`{}`), Capabilities: []string{"ugc_text", "ugc_tags"}, OfferKeys: []string{"text", "tags"}}
}

func TestAuthorExecutionRegistrationRequiresActualDistinctServiceIdentities(t *testing.T) {
	v := authorExecutionTestRegistration()
	if ValidateAuthorExecutionService(v) != nil {
		t.Fatal("valid registered local fixture rejected")
	}
	for _, mutate := range []func(*AuthorExecutionServiceRegistration){
		func(x *AuthorExecutionServiceRegistration) { x.DiscoveryLogin = x.ExecutionLogin },
		func(x *AuthorExecutionServiceRegistration) { x.WorkerID = "fake_worker" },
		func(x *AuthorExecutionServiceRegistration) { x.Version = 0 },
		func(x *AuthorExecutionServiceRegistration) { x.ExecutionKind = "production" },
		func(x *AuthorExecutionServiceRegistration) { x.Capabilities = nil },
	} {
		bad := v
		mutate(&bad)
		if ValidateAuthorExecutionService(bad) == nil {
			t.Fatal("invalid actual registration accepted")
		}
	}
}

func TestAuthorExecutionRegistrationRejectsMissingWriterContinuityAndMalformedConfiguration(t *testing.T) {
	v := authorExecutionTestRegistration()
	v.WriterID = "de_writer_" + strings.Repeat("0", 26)
	v.AuthorityIdentityHash = "sha256:" + strings.Repeat("d", 64)
	if ValidateAuthorExecutionService(v) != nil {
		t.Fatal("actual writer registration rejected")
	}
	for _, mutate := range []func(*AuthorExecutionServiceRegistration){
		func(v *AuthorExecutionServiceRegistration) { v.WriterID = "" },
		func(v *AuthorExecutionServiceRegistration) { v.WriterID = "de_worker_" + strings.Repeat("0", 26) },
		func(v *AuthorExecutionServiceRegistration) { v.AuthorityIdentityHash = "" },
		func(v *AuthorExecutionServiceRegistration) {
			v.AuthorityIdentityHash = "sha256:" + strings.Repeat("A", 64)
		},
		func(v *AuthorExecutionServiceRegistration) { v.CanonicalConfigurationJSON = []byte(`not-json`) },
	} {
		bad := CloneAuthorExecutionService(v)
		mutate(&bad)
		if ValidateAuthorExecutionService(bad) == nil {
			t.Error("incomplete writer continuity or malformed configuration accepted")
		}
	}
}

func TestAuthorExecutionOwnerLocatorCannotBorrowWorldScope(t *testing.T) {
	v := AuthorExecutionLocator{Scope: Scope{TenantID: "de_tenant_" + strings.Repeat("0", 26), PrincipalID: "de_principal_" + strings.Repeat("0", 26), Region: "test"}, TaskID: "de_job_" + strings.Repeat("0", 26), OperationID: "de_perfop_" + strings.Repeat("0", 26)}
	if ValidateAuthorExecutionLocator(v) != nil {
		t.Fatal("owner locator rejected")
	}
	v.Scope.BranchID = "invented_branch"
	if ValidateAuthorExecutionLocator(v) == nil {
		t.Fatal("world scope borrowed")
	}
}

func TestAuthorExecutionMetadataRejectsMalformedOwnerAndRegion(t *testing.T) {
	base := AuthorExecutionLocator{Scope: Scope{TenantID: "de_tenant_" + strings.Repeat("0", 26), PrincipalID: "de_principal_" + strings.Repeat("0", 26), Region: strings.Repeat("界", 64)}, TaskID: "de_job_" + strings.Repeat("0", 26), OperationID: "de_perfop_" + strings.Repeat("0", 26)}
	if ValidateAuthorExecutionLocator(base) != nil {
		t.Fatal("64 Unicode scalar region rejected")
	}
	for _, mutate := range []func(*AuthorExecutionLocator){func(v *AuthorExecutionLocator) { v.Scope.TenantID = "tenant" }, func(v *AuthorExecutionLocator) { v.Scope.PrincipalID = "principal" }, func(v *AuthorExecutionLocator) { v.Scope.Region = "bad\nregion" }, func(v *AuthorExecutionLocator) { v.Scope.Region = string([]byte{255}) }, func(v *AuthorExecutionLocator) { v.Scope.Region = strings.Repeat("界", 65) }} {
		v := base
		mutate(&v)
		if ValidateAuthorExecutionLocator(v) == nil {
			t.Fatal("malformed owner/region accepted")
		}
	}
	for _, region := range []string{"bad\x00region", string([]byte{255}), strings.Repeat("界", 65)} {
		v := authorExecutionTestRegistration()
		v.Region = region
		if ValidateAuthorExecutionService(v) == nil {
			t.Fatal("malformed service region accepted")
		}
	}
}

func TestAuthorExecutionContextBudgetUsesCompleteCanonicalBytes(t *testing.T) {
	if ValidateAuthorExecutionContextBytes(1048576) != nil {
		t.Fatal("inclusive complete context limit rejected")
	}
	for _, n := range []uint64{0, 1048577, ^uint64(0)} {
		if ValidateAuthorExecutionContextBytes(n) == nil {
			t.Fatal("invalid complete context budget", n)
		}
	}
	if _, e := AuthorExecutionLeaseUntil(time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), time.Duration(91)*time.Second, time.Date(2026, 11, 1, 1, 0, 0, 0, time.UTC)); e == nil {
		t.Fatal("unbounded lease accepted")
	}
}

func TestAuthorExecutionLeaseCannotComputeAfterExpiryRevocationOrUnknownEvidence(t *testing.T) {
	now := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	task := authorExecutionTestTask(now)
	lease := AuthorExecutionLeaseFromTask(task)
	if !AuthorExecutionCanCompute(task, lease, now) {
		t.Fatal("exact live local lease denied")
	}
	for _, mutate := range []func(*AuthorExecutionTask){func(v *AuthorExecutionTask) { v.LeaseUntil = now }, func(v *AuthorExecutionTask) { v.ServiceActive = false }, func(v *AuthorExecutionTask) { v.CurrentServiceAuthorizationVersion = 2 }, func(v *AuthorExecutionTask) { v.HasUnknownDispatch = true }, func(v *AuthorExecutionTask) { v.HasConsumedDispatch = true }, func(v *AuthorExecutionTask) { v.HasPrepared = true }, func(v *AuthorExecutionTask) { v.LeaseEpoch++ }, func(v *AuthorExecutionTask) { v.TaskVersion++ }} {
		bad := task
		mutate(&bad)
		if AuthorExecutionCanCompute(bad, lease, now) {
			t.Fatal("stale/unsafe execution admitted")
		}
	}
}
func TestAuthorExecutionTaskDecisionSeparatesLeaseExpiryFromNegativeAuthority(t *testing.T) {
	now := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	v := authorExecutionTestTask(now)
	v.LeaseUntil = now
	if AuthorExecutionTaskDecision(v, now) != "handoff_required" {
		t.Fatal("expiry must request proof, not execute or release")
	}
	v.ServiceActive = false
	if AuthorExecutionTaskDecision(v, now) != "negative_recovery_required" {
		t.Fatal("inactive task lost cleanup path")
	}
	v.HasUnknownDispatch = true
	if AuthorExecutionTaskDecision(v, now) != "inspect_original" {
		t.Fatal("unknown evidence cannot become negative")
	}
}

func authorExecutionTestTask(now time.Time) AuthorExecutionTask {
	h := "sha256:" + strings.Repeat("a", 64)
	id := strings.Repeat("0", 26)
	return AuthorExecutionTask{AuthorExecutionLocator: AuthorExecutionLocator{Scope: Scope{TenantID: "de_tenant_" + id, PrincipalID: "de_principal_" + id, Region: "test"}, TaskID: "de_job_" + id, OperationID: "de_perfop_" + id}, AdmissionHash: h, AdmissionRequestFingerprint: h, TaskHash: h, ContextHash: h, ContextCanonicalBytes: 1, ServiceKey: "local_author", ServiceVersion: 1, ConfigurationHash: h, HandlerVersion: h, RecipeVersion: h, CanonicalContextRecipeJSON: []byte(`{}`), CanonicalConfigurationJSON: []byte(`{}`), WorkerID: "de_worker_" + id, AssignmentID: "de_assignment_" + id, WriterID: "de_writer_" + id, AssignedServiceLogin: "actual_exec", WriterEvidenceHash: h, AuthorityGeneration: 1, AuthorityIdentityHash: h, State: "LEASED", TaskVersion: 2, RunnerID: "de_worker_" + strings.Repeat("1", 26), ClaimID: "de_claim_" + strings.Repeat("1", 26), LeaseEpoch: 1, LeaseUntil: now.Add(time.Minute), AvailableAt: now, DeadlineAt: now.Add(5 * time.Minute), ClockAt: now, ControlVersion: 1, Fence: 1, ServiceActive: true, LeaseServiceAuthorizationVersion: 1, CurrentServiceAuthorizationVersion: 1}
}
func TestAuthorExecutionPureComputeRejectsMalformedTaskIdentityAndCounters(t *testing.T) {
	now := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	task := authorExecutionTestTask(now)
	for _, mutate := range []func(*AuthorExecutionTask){func(t *AuthorExecutionTask) { t.Scope.TenantID = "fake" }, func(t *AuthorExecutionTask) { t.WorkerID = "fake" }, func(t *AuthorExecutionTask) { t.ContextCanonicalBytes = 1048577 }, func(t *AuthorExecutionTask) { t.AuthorityGeneration = 0 }, func(t *AuthorExecutionTask) { t.ControlVersion = 0 }, func(t *AuthorExecutionTask) { t.Fence = 0 }, func(t *AuthorExecutionTask) { t.CurrentServiceAuthorizationVersion = 0 }} {
		bad := task
		mutate(&bad)
		if AuthorExecutionCanCompute(bad, AuthorExecutionLeaseFromTask(bad), now) {
			t.Fatal("malformed pure task became execution authority")
		}
	}
}
