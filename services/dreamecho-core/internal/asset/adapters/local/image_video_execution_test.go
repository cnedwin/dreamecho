//go:build windows

package local

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"dreamecho.local/core/internal/asset/domain"
)

func TestVisualIntentRecoveryRangeAndPermanentTombstone(t *testing.T) {
	store, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	ctx := context.Background()
	key := []byte(strings.Repeat("k", 32))
	digest := sum([]byte("fixture"))
	id := domain.ImageVideoStageIdentity{SchemaVersion: "2", OwnerScopeHash: digest, OperationID: "de_perfop_" + strings.Repeat("0", 26), ProviderCallID: "de_providercall_" + strings.Repeat("0", 26), RequestHash: digest, ConfigurationHash: digest, InputHash: digest, SourceHash: digest, OutputRightsHash: digest}
	// Quarantine intentionally accepts bytes without claiming they are decoded.
	body := []byte("quarantined bytes; no image/probe acceptance claim")
	stage, e := store.StageVisual(ctx, id, "image/png", body, key)
	if e != nil {
		t.Fatal(e)
	}
	_, journal, _, e := visualNames(id)
	if e != nil {
		t.Fatal(e)
	}
	if e = store.root.Remove(journal); e != nil {
		t.Fatal(e)
	}
	recovered, actual, e := store.RecoverVisualIntent(ctx, id, "image/png", sum(body), int64(len(body)), key)
	if e != nil || string(actual) != string(body) || recovered.Object.ContentHash != stage.Object.ContentHash {
		t.Fatalf("exact durable intent recovery failed: %v", e)
	}
	part, e := store.ReadVisualRange(ctx, id, 4, 7)
	if e != nil || string(part) != string(body[4:11]) {
		t.Fatalf("actual range mismatch: %q %v", part, e)
	}
	if e = store.EraseVisual(ctx, id); e != nil {
		t.Fatal(e)
	}
	if _, e = store.ReadVisualRange(ctx, id, 0, 1); !errors.Is(e, domain.ErrRevoked) {
		t.Fatalf("erased range was readable: %v", e)
	}
	if _, e = store.StageVisual(ctx, id, "image/png", body, key); !errors.Is(e, domain.ErrRevoked) {
		t.Fatalf("erased call was resurrected: %v", e)
	}
	if _, e = store.root.Open(stage.Object.ObjectVersionID); !errors.Is(e, os.ErrNotExist) {
		t.Fatalf("physical original bytes remain: %v", e)
	}
}
