package local

import (
	"context"
	"errors"
	"os"
	"testing"

	"dreamecho.local/core/internal/asset/domain"
)

func TestGeneratedStageRecoveryAndIrreversibleErasure(t *testing.T) {
	s, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	ctx := context.Background()
	body := []byte("RIFF\x10\x00\x00\x00WAVEcontrolled-pcm")
	key := []byte("01234567890123456789012345678901")
	g := domain.GeneratedStage{IdentityHash: sum([]byte("original-stage")), OperationID: "de_perfop_00000000000000000000000001", ProviderCallID: "de_providercall_00000000000000000000000001", RequestHash: sum([]byte("request")), ConfigurationHash: sum([]byte("configuration")), InputHash: sum([]byte("input")), VoiceProvenanceHash: sum([]byte("voice")), MIME: "audio/wav", DurationMs: 1000}
	g.Object.ContentHash = sum(body)
	stored, e := s.StageGenerated(ctx, g, body, key)
	if e != nil {
		t.Fatal(e)
	}
	recovered, e := s.RecoverGenerated(ctx, g, key)
	if e != nil || recovered.Object.ContentHash != stored.Object.ContentHash {
		t.Fatalf("recover original bytes: %v", e)
	}
	if e = s.ReleaseGenerated(ctx, stored); e != nil {
		t.Fatal(e)
	}
	if _, e = s.RecoverGenerated(ctx, g, key); !errors.Is(e, domain.ErrRevoked) {
		t.Fatalf("erased original recovered: %v", e)
	}
	if _, e = s.StageGenerated(ctx, g, body, key); !errors.Is(e, domain.ErrRevoked) {
		t.Fatalf("erased original rewritten: %v", e)
	}
	if _, e = s.root.Open(stored.Object.ObjectVersionID); !errors.Is(e, os.ErrNotExist) {
		t.Fatalf("physical bytes remain: %v", e)
	}
}
