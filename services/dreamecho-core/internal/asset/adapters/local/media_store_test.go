package local

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"dreamecho.local/core/internal/asset/domain"
)

func TestControlledMediaStoreActualBytesRangesAndErasure(t *testing.T) {
	s, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	ctx := context.Background()
	b := bytes.Repeat([]byte("licensed fixture bytes"), 20000)
	stored, e := s.Put(ctx, bytes.NewReader(b), domain.MaxAssetBytes)
	if e != nil {
		t.Fatal(e)
	}
	h := sha256.Sum256(b)
	if stored.ContentHash != "sha256:"+hex.EncodeToString(h[:]) || stored.Bytes != int64(len(b)) || len(stored.ChunkHashes) != 2 || !objectKey.MatchString(stored.ObjectVersionID) {
		t.Fatalf("actual object proof mismatch: %+v", stored)
	}
	rangeBody, e := s.ReadRange(ctx, stored.ObjectVersionID, 7, 100)
	if e != nil || !bytes.Equal(rangeBody, b[7:107]) {
		t.Fatal("range bytes mismatch", e)
	}
	for _, key := range []string{"../secret", "https://example.invalid/asset", "C:\\private\\file", stored.ObjectVersionID + "/../other"} {
		if _, e = s.ReadRange(ctx, key, 0, 1); e == nil {
			t.Fatal("uncontrolled locator accepted", key)
		}
	}
	if _, e = s.ReadRange(ctx, stored.ObjectVersionID, stored.Bytes, 1); e == nil {
		t.Fatal("out-of-bounds range accepted")
	}
	if e = s.Erase(ctx, stored.ObjectVersionID); e != nil {
		t.Fatal(e)
	}
	if e = s.Erase(ctx, stored.ObjectVersionID); e != nil {
		t.Fatal("erasure not idempotent", e)
	}
	if _, e = s.ReadRange(ctx, stored.ObjectVersionID, 0, 1); e == nil {
		t.Fatal("erased bytes returned")
	}
}
func TestControlledMediaStoreRejectsOversizeBeforeRegister(t *testing.T) {
	s, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if _, e = s.Put(context.Background(), bytes.NewReader([]byte("too many bytes")), 3); e == nil {
		t.Fatal("oversize object accepted")
	}
}
