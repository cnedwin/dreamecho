package local

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"

	"dreamecho.local/core/internal/asset/domain"
	"dreamecho.local/core/internal/asset/ports"
)

var _ ports.GeneratedObjectStore = (*Store)(nil)

type generatedEnvelope struct {
	Stage domain.GeneratedStage `json:"stage"`
	Proof string                `json:"proof"`
}

func generatedKey(s domain.GeneratedStage) (string, error) {
	if len(s.IdentityHash) != 71 || !strings.HasPrefix(s.IdentityHash, "sha256:") || !objectKey.MatchString("media_"+s.IdentityHash[7:]) || len(s.OperationID) < 1 || len(s.ProviderCallID) < 1 {
		return "", domain.ErrInvalid
	}
	return "stage_" + s.IdentityHash[7:] + ".json", nil
}
func generatedProof(s domain.GeneratedStage, key []byte) string {
	b, _ := json.Marshal(s)
	m := hmac.New(sha256.New, key)
	_, _ = m.Write(b)
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}
func (s *Store) generatedErased(g domain.GeneratedStage) (bool, error) {
	name, e := generatedKey(g)
	if e != nil {
		return false, e
	}
	f, e := s.root.Open("erased_" + name)
	if errors.Is(e, os.ErrNotExist) {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	_ = f.Close()
	return true, nil
}
func (s *Store) StageGenerated(ctx context.Context, g domain.GeneratedStage, b, key []byte) (domain.GeneratedStage, error) {
	name, e := generatedKey(g)
	if e != nil || s == nil || s.root == nil || len(key) < 32 || len(b) == 0 || len(b) > 16*1024*1024 || g.Object.ContentHash != sum(b) {
		return g, domain.ErrInvalid
	}
	if existing, e := s.RecoverGenerated(ctx, g, key); e == nil {
		return existing, nil
	} else if !errors.Is(e, os.ErrNotExist) {
		return g, e
	}
	// Deterministic opaque object identity keeps crash recovery subordinate to
	// this original consumption. Exclusive creation prevents overwrite/re-send.
	g.Object.ObjectVersionID = "media_" + g.IdentityHash[7:]
	g.Object.Bytes = int64(len(b))
	g.Object.ChunkHashes = nil
	for start := int64(0); start < int64(len(b)); start += domain.ChunkBytes {
		end := start + domain.ChunkBytes
		if end > int64(len(b)) {
			end = int64(len(b))
		}
		g.Object.ChunkHashes = append(g.Object.ChunkHashes, sum(b[start:end]))
	}
	f, e := s.root.OpenFile(g.Object.ObjectVersionID, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return g, e
	}
	// The object exists before the last pre-write tombstone check. An eraser
	// either removes this existing object or leaves a durable pending delete;
	// no audio bytes may be written to an object created after erasure.
	if erased, err := s.generatedErased(g); err != nil || erased {
		_ = f.Close()
		_ = s.root.Remove(g.Object.ObjectVersionID)
		return g, domain.ErrRevoked
	}
	_, e = f.Write(b)
	if e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e == nil {
		e = closeErr
	}
	if e != nil {
		_ = s.root.Remove(g.Object.ObjectVersionID)
		return g, e
	}
	if erased, err := s.generatedErased(g); err != nil || erased {
		_ = s.root.Remove(g.Object.ObjectVersionID)
		return g, domain.ErrRevoked
	}
	raw, _ := json.Marshal(generatedEnvelope{Stage: g, Proof: generatedProof(g, key)})
	f, e = s.root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return g, e
	}
	_, e = f.Write(raw)
	if e == nil {
		e = f.Sync()
	}
	closeErr = f.Close()
	if e == nil {
		e = closeErr
	}
	if e != nil {
		return g, e
	}
	return g, nil
}
func (s *Store) RecoverGenerated(ctx context.Context, expected domain.GeneratedStage, key []byte) (domain.GeneratedStage, error) {
	name, e := generatedKey(expected)
	if e != nil || s == nil || s.root == nil || len(key) < 32 {
		return expected, domain.ErrInvalid
	}
	if e = ctx.Err(); e != nil {
		return expected, e
	}
	if erased, err := s.generatedErased(expected); err != nil || erased {
		return expected, domain.ErrRevoked
	}
	f, e := s.root.Open(name)
	if e != nil {
		return expected, e
	}
	raw, e := io.ReadAll(io.LimitReader(f, 65537))
	_ = f.Close()
	var envelope generatedEnvelope
	if e != nil || len(raw) > 65536 || json.Unmarshal(raw, &envelope) != nil || !hmac.Equal([]byte(generatedProof(envelope.Stage, key)), []byte(envelope.Proof)) {
		return expected, domain.ErrConflict
	}
	g := envelope.Stage
	if g.IdentityHash != expected.IdentityHash || g.OperationID != expected.OperationID || g.ProviderCallID != expected.ProviderCallID || g.RequestHash != expected.RequestHash || g.InputHash != expected.InputHash || g.ConfigurationHash != expected.ConfigurationHash || g.VoiceProvenanceHash != expected.VoiceProvenanceHash || g.Object.ObjectVersionID != "media_"+g.IdentityHash[7:] || g.Object.Bytes < 1 || g.Object.Bytes > 16*1024*1024 || g.DurationMs < 1 || g.DurationMs > 120000 {
		return expected, domain.ErrConflict
	}
	f, e = s.root.Open(g.Object.ObjectVersionID)
	if e != nil {
		return expected, e
	}
	body, e := io.ReadAll(io.LimitReader(f, g.Object.Bytes+1))
	_ = f.Close()
	defer func() {
		for i := range body {
			body[i] = 0
		}
	}()
	if e != nil || int64(len(body)) != g.Object.Bytes || sum(body) != g.Object.ContentHash || !domain.MatchesMediaType(g.MIME, body) {
		return expected, domain.ErrConflict
	}
	chunks := []string{}
	for at := int64(0); at < g.Object.Bytes; at += domain.ChunkBytes {
		end := at + domain.ChunkBytes
		if end > g.Object.Bytes {
			end = g.Object.Bytes
		}
		chunks = append(chunks, sum(body[at:end]))
	}
	a, _ := json.Marshal(chunks)
	b, _ := json.Marshal(g.Object.ChunkHashes)
	if !bytes.Equal(a, b) {
		return expected, domain.ErrConflict
	}
	return g, nil
}
func (s *Store) ReleaseGenerated(ctx context.Context, g domain.GeneratedStage) error {
	if s == nil || s.root == nil {
		return domain.ErrUnavailable
	}
	if e := ctx.Err(); e != nil {
		return e
	}
	name, e := generatedKey(g)
	if e != nil {
		return e
	}
	if g.Object.ObjectVersionID != "media_"+g.IdentityHash[7:] {
		return domain.ErrInvalid
	}
	f, err := s.root.OpenFile("erased_"+name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err == nil {
		_, err = f.Write([]byte(g.IdentityHash))
		if err == nil {
			err = f.Sync()
		}
		closeErr := f.Close()
		if err == nil {
			err = closeErr
		}
	}
	if err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	e = s.root.Remove(g.Object.ObjectVersionID)
	if e != nil && !errors.Is(e, os.ErrNotExist) {
		return e
	}
	e = s.root.Remove(name)
	if errors.Is(e, os.ErrNotExist) {
		return nil
	}
	return e
}
func (s *Store) AcknowledgeGenerated(ctx context.Context, g domain.GeneratedStage) error {
	if s == nil || s.root == nil {
		return domain.ErrUnavailable
	}
	if e := ctx.Err(); e != nil {
		return e
	}
	name, e := generatedKey(g)
	if e != nil {
		return e
	}
	e = s.root.Remove(name)
	if errors.Is(e, os.ErrNotExist) {
		return nil
	}
	return e
}
