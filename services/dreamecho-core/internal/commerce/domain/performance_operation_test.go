package domain

import "testing"

func TestPerformanceOperationFamiliesPreserveFixedCanonicalNamespaces(t *testing.T) {
	if PerformanceAdmissionFamily != "performance_admission" {
		t.Fatalf("admission namespace=%s", PerformanceAdmissionFamily)
	}
	if PerformanceCancellationFamily != "performance_cancellation" {
		t.Fatalf("cancellation namespace=%s", PerformanceCancellationFamily)
	}
}

func TestPerformanceOperationActorSeparatesUserExpiryAndAssignedWorker(t *testing.T) {
	a := PerformanceOperationActor{TenantID: "de_tenant_00000000000000000000000000", PrincipalID: "de_principal_00000000000000000000000000", Region: "ap-southeast-1", RequiredRole: "AUTHOR", AuthorizationVersion: 1, SubjectExpiresAt: "2026-11-01T00:00:00.000000001Z", Intent: "operation_create"}
	if e := ValidatePerformanceOperationActor(a); e != nil {
		t.Fatal(e)
	}
	for _, mutate := range []func(*PerformanceOperationActor){func(x *PerformanceOperationActor) { x.RequiredRole = "PLAYER" }, func(x *PerformanceOperationActor) { x.SubjectExpiresAt = "" }, func(x *PerformanceOperationActor) { x.Intent = "terminal_commit" }} {
		bad := a
		mutate(&bad)
		if ValidatePerformanceOperationActor(bad) == nil {
			t.Fatal("borrowed role/expiry/terminal accepted")
		}
	}
	worker := PerformanceTerminalActor{TenantID: a.TenantID, PrincipalID: a.PrincipalID, Region: a.Region, OperationID: "de_perfop_00000000000000000000000000", WorkerID: "de_worker_00000000000000000000000000", AssignmentID: "de_assignment_00000000000000000000000000", AssignedServiceLogin: "dreamecho_core", WriterID: "de_writer_00000000000000000000000000", ControlVersion: 1, Fence: 1, AuthorityGeneration: 1, WriterEvidenceHash: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}
	if e := ValidatePerformanceTerminalActor(worker); e != nil {
		t.Fatal(e)
	}
	worker.AssignmentID = worker.OperationID
	if ValidatePerformanceTerminalActor(worker) == nil {
		t.Fatal("fake assignment accepted")
	}
}
func TestPerformanceTerminalActorRejectsUnassignedZeroOrForeignWriter(t *testing.T) {
	a := PerformanceTerminalActor{TenantID: "de_tenant_00000000000000000000000000", PrincipalID: "de_principal_00000000000000000000000000", Region: "ap-southeast-1", OperationID: "de_perfop_00000000000000000000000000", WorkerID: "de_worker_00000000000000000000000000", AssignmentID: "de_assignment_00000000000000000000000000", AssignedServiceLogin: "dreamecho_core", WriterID: "de_writer_00000000000000000000000000", ControlVersion: 1, Fence: 1, AuthorityGeneration: 1, WriterEvidenceHash: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}
	for _, change := range []func(*PerformanceTerminalActor){func(x *PerformanceTerminalActor) { x.ControlVersion = 0 }, func(x *PerformanceTerminalActor) { x.Fence = 0 }, func(x *PerformanceTerminalActor) { x.WriterID = "session_user" }, func(x *PerformanceTerminalActor) { x.AssignedServiceLogin = "not a database login" }} {
		v := a
		change(&v)
		if ValidatePerformanceTerminalActor(v) == nil {
			t.Fatal("invented/unassigned worker context accepted")
		}
	}
}
func TestPerformanceControlPreparedRequiresCompleteDurableResult(t *testing.T) {
	c := PerformanceControlWitness{OperationID: "de_perfop_00000000000000000000000000", CommitKey: "de_commit_00000000000000000000000000", ExecutionDeadlineAt: "2026-11-01T01:00:00Z", Status: "prepared", ControlVersion: 2, Fence: 1, AuthorityGeneration: 1, WorkerID: "de_worker_00000000000000000000000000", AssignmentID: "de_assignment_00000000000000000000000000", AssignedServiceLogin: "dreamecho_core", WriterID: "de_writer_00000000000000000000000000", WriterEvidenceHash: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}
	if ValidatePerformanceControlWitness(c) == nil {
		t.Fatal("memory-only prepared state accepted without durable result binding")
	}
}
