package domain

import (
	"crypto/ed25519"
	"testing"
)

func TestCapabilitySupplierReceiptBindsSourceValueAcrossDecode(t *testing.T) {
	key, call, authority, evidence, now := billingFixture(t)
	call.Origin = "capability_execution"
	call.CapabilityExecution = &ProviderBillingCapabilitySource{Kind: "author_creator", RequiredRole: "AUTHOR", TaskID: "de_job_00000000000000000000000000", DispatchID: "de_dispatch_00000000000000000000000000", Action: "generate"}
	evidence.Binding.Call = call
	if _, err := VerifyProviderBillingEvidence(testEvidenceCodec, signedBillingFixture(t, key, evidence), key.Public().(ed25519.PublicKey), authority, call, now); err != nil {
		t.Fatalf("decoded equal source rejected: %v", err)
	}
	different := *call.CapabilityExecution
	different.TaskID = "de_job_00000000000000000000000001"
	evidence.Binding.Call.CapabilityExecution = &different
	if _, err := VerifyProviderBillingEvidence(testEvidenceCodec, signedBillingFixture(t, key, evidence), key.Public().(ed25519.PublicKey), authority, call, now); err == nil {
		t.Fatal("signed other task source accepted")
	}
}

func TestCapabilityWorldStageUsesRealWorldWithoutPerformanceOperation(t *testing.T) {
	_, call, _, _, _ := billingFixture(t)
	call.Origin = "capability_execution"
	call.OperationID = ""
	call.InstanceID = "de_instance_00000000000000000000000000"
	call.BranchID = "de_branch_00000000000000000000000000"
	call.TurnID = "de_turn_00000000000000000000000000"
	call.RunID = "de_run_00000000000000000000000000"
	call.CapabilityExecution = &ProviderBillingCapabilitySource{Kind: "world_actor_stage", RequiredRole: "PLAYER", Stage: "private_planner", ActorCharacterID: "de_character_00000000000000000000000000", DispatchID: "de_dispatch_00000000000000000000000000", Action: "generate"}
	if !ValidProviderBillingCall(call) {
		t.Fatal("actual World stage source rejected")
	}
	call.OperationID = "de_perfop_00000000000000000000000000"
	if ValidProviderBillingCall(call) {
		t.Fatal("invented performance operation allowed on World stage")
	}
}
