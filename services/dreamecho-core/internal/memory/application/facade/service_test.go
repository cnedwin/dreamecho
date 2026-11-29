package facade_test

import (
	"context"
	"dreamecho.local/core/internal/memory/application/facade"
	"strings"
	"testing"
)

func TestRejectInvalidUnscopedAndMismatchedBody(t *testing.T) {
	s := facade.NewService(nil)
	if _, err := s.LockGovernance(context.Background(), facade.Scope{}); err == nil {
		t.Fatal("accepted missing scope/repository")
	}
	id := func(k string) string { return "de_" + k + "_" + strings.Repeat("1", 26) }
	scope := facade.Scope{TenantID: id("tenant"), PrincipalID: id("principal"), Region: "test", InstanceID: id("instance"), BranchID: id("branch")}
	if _, err := s.CreateInputSource(context.Background(), scope, facade.InputSource{SourceID: id("source"), Kind: "message", Text: "private", BodyHash: "sha256:" + strings.Repeat("0", 64)}); err == nil {
		t.Fatal("accepted false source hash")
	}
}
func TestEvidenceAppendRejectsClaimReplacement(t *testing.T) {
	s := facade.NewService(nil)
	if err := s.AppendEvidence(context.Background(), facade.Scope{}, "", facade.EvidenceComponent{Role: "claim", Text: "replacement"}); err == nil {
		t.Fatal("claim replacement accepted as append")
	}
}
