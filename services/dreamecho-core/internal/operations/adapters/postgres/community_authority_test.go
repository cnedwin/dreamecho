package postgres

import (
	"context"
	"testing"

	"dreamecho.local/core/internal/operations/ports"
)

func TestCommunityAuthorityRequiresLiveTransaction(t *testing.T) {
	store := NewCommunityAuthorityStore()
	subject := ports.CommunityAuthoritySubject{TenantID: "tenant", PrincipalID: "principal", Region: "region", SessionEpoch: 1, AuthorizationVersion: 2}
	if _, err := store.CheckOriginal(context.Background(), subject, "key"); err == nil {
		t.Fatal("original check accepted a context without a transaction")
	}
	if _, err := store.CheckPurpose(context.Background(), subject, "community_text_review"); err == nil {
		t.Fatal("purpose check accepted a context without a transaction")
	}
}
