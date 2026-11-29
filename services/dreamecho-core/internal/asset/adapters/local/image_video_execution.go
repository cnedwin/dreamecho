package local

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"dreamecho.local/core/internal/asset/application/codec"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"os"

	"dreamecho.local/core/internal/asset/domain"
	"dreamecho.local/core/internal/asset/ports"
)

var _ ports.ImageVideoQuarantineStore = (*Store)(nil)

type visualEnvelope struct {
	Stage domain.ImageVideoQuarantineStage `json:"stage"`
	Proof string                           `json:"proof"`
}

func visualNames(id domain.ImageVideoStageIdentity) (string, string, string, error) {
	h, e := codec.ImageVideoIdentityHash(id)
	if e != nil {
		return "", "", "", e
	}
	suffix := h[7:]
	return "visual_" + suffix, "visual_stage_" + suffix + ".json", "visual_erased_" + suffix, e
}
func visualProof(stage domain.ImageVideoQuarantineStage, key []byte) string {
	raw, _ := json.Marshal(stage)
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write(raw)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
func (s *Store) VisualTombstoned(ctx context.Context, id domain.ImageVideoStageIdentity) (bool, error) {
	if s == nil || s.root == nil {
		return false, domain.ErrUnavailable
	}
	if e := ctx.Err(); e != nil {
		return false, e
	}
	_, _, tombstone, e := visualNames(id)
	if e != nil {
		return false, e
	}
	f, e := s.root.Open(tombstone)
	if errors.Is(e, os.ErrNotExist) {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	_ = f.Close()
	return true, nil
}
func (s *Store) StageVisual(ctx context.Context, id domain.ImageVideoStageIdentity, mime string, body, key []byte) (domain.ImageVideoQuarantineStage, error) {
	var stage domain.ImageVideoQuarantineStage
	release, lockError := s.lockVisual(ctx, id)
	if lockError != nil {
		return stage, lockError
	}
	defer release()
	if s == nil || s.root == nil || len(key) < 32 || len(key) > 64 || len(body) < 1 || len(body) > domain.MaxGeneratedVisualBytes || (mime != "image/png" && mime != "image/jpeg" && mime != "video/mp4" && mime != "video/webm") {
		return stage, domain.ErrInvalid
	}
	object, journal, _, e := visualNames(id)
	if e != nil {
		return stage, e
	}
	erased, e := s.VisualTombstoned(ctx, id)
	if e != nil {
		return stage, e
	}
	if erased {
		return stage, domain.ErrRevoked
	}
	if old, b, e := s.RecoverVisual(ctx, id, key); e == nil {
		defer func() {
			for i := range b {
				b[i] = 0
			}
		}()
		if old.DeclaredMIME != mime || old.Object.ContentHash != sum(body) {
			return stage, domain.ErrConflict
		}
		return old, nil
	} else if !errors.Is(e, os.ErrNotExist) {
		return stage, e
	}
	hash, e := codec.ImageVideoIdentityHash(id)
	if e != nil {
		return stage, e
	}
	stage = domain.ImageVideoQuarantineStage{Identity: id, IdentityHash: hash, DeclaredMIME: mime, Object: domain.StoredObject{ObjectVersionID: object, ContentHash: sum(body), Bytes: int64(len(body)), ChunkHashes: []string{}}}
	for at := int64(0); at < int64(len(body)); at += domain.ChunkBytes {
		end := at + domain.ChunkBytes
		if end > int64(len(body)) {
			end = int64(len(body))
		}
		stage.Object.ChunkHashes = append(stage.Object.ChunkHashes, sum(body[at:end]))
	}
	f, e := s.root.OpenFile(object, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return stage, e
	}
	if erased, e := s.VisualTombstoned(ctx, id); e != nil || erased {
		_ = f.Close()
		_ = s.root.Remove(object)
		return stage, domain.ErrRevoked
	}
	_, e = f.Write(body)
	if e == nil {
		e = f.Sync()
	}
	closed := f.Close()
	if e == nil {
		e = closed
	}
	if e != nil {
		_ = s.root.Remove(object)
		return stage, e
	}
	if erased, e := s.VisualTombstoned(ctx, id); e != nil || erased {
		_ = s.root.Remove(object)
		return stage, domain.ErrRevoked
	}
	raw, _ := json.Marshal(visualEnvelope{Stage: stage, Proof: visualProof(stage, key)})
	f, e = s.root.OpenFile(journal, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return stage, e
	}
	_, e = f.Write(raw)
	if e == nil {
		e = f.Sync()
	}
	closed = f.Close()
	if e == nil {
		e = closed
	}
	if e != nil {
		return stage, e
	}
	if erased, e := s.VisualTombstoned(ctx, id); e != nil || erased {
		_ = s.root.Remove(object)
		_ = s.root.Remove(journal)
		return stage, domain.ErrRevoked
	}
	return stage, nil
}
func (s *Store) RecoverVisual(ctx context.Context, id domain.ImageVideoStageIdentity, key []byte) (domain.ImageVideoQuarantineStage, []byte, error) {
	var stage domain.ImageVideoQuarantineStage
	if s == nil || s.root == nil || len(key) < 32 || len(key) > 64 {
		return stage, nil, domain.ErrUnavailable
	}
	object, journal, _, e := visualNames(id)
	if e != nil {
		return stage, nil, e
	}
	erased, e := s.VisualTombstoned(ctx, id)
	if e != nil {
		return stage, nil, e
	}
	if erased {
		return stage, nil, domain.ErrRevoked
	}
	f, e := s.root.Open(journal)
	if e != nil {
		return stage, nil, e
	}
	raw, e := io.ReadAll(io.LimitReader(f, 32769))
	_ = f.Close()
	if e != nil || len(raw) > 32768 {
		return stage, nil, domain.ErrConflict
	}
	var envelope visualEnvelope
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&envelope) != nil || !hmac.Equal([]byte(envelope.Proof), []byte(visualProof(envelope.Stage, key))) {
		return stage, nil, domain.ErrConflict
	}
	var extra any
	if !errors.Is(decoder.Decode(&extra), io.EOF) {
		return stage, nil, domain.ErrConflict
	}
	stage = envelope.Stage
	hash, e := codec.ImageVideoIdentityHash(id)
	if e != nil || stage.Identity != id || stage.IdentityHash != hash || stage.Object.ObjectVersionID != object || stage.Object.Bytes < 1 || stage.Object.Bytes > domain.MaxGeneratedVisualBytes {
		return stage, nil, domain.ErrConflict
	}
	f, e = s.root.Open(object)
	if e != nil {
		return stage, nil, e
	}
	body, e := io.ReadAll(io.LimitReader(f, stage.Object.Bytes+1))
	_ = f.Close()
	invalid := e != nil || int64(len(body)) != stage.Object.Bytes || sum(body) != stage.Object.ContentHash
	chunks := []string{}
	for at := int64(0); at < int64(len(body)); at += domain.ChunkBytes {
		end := at + domain.ChunkBytes
		if end > int64(len(body)) {
			end = int64(len(body))
		}
		chunks = append(chunks, sum(body[at:end]))
	}
	if !bytes.Equal(mustVisualJSON(chunks), mustVisualJSON(stage.Object.ChunkHashes)) {
		invalid = true
	}
	if erased, e = s.VisualTombstoned(ctx, id); e != nil || erased {
		invalid = true
	}
	if invalid {
		for i := range body {
			body[i] = 0
		}
		return stage, nil, domain.ErrConflict
	}
	// No MIME/decode success is inferred here. These are quarantine bytes only.
	return stage, body, nil
}
func mustVisualJSON(v any) []byte { b, _ := json.Marshal(v); return b }

// A visual object is deliberately outside the legacy media_ namespace. Only
// its complete call-bound identity can locate it; HTTP still requires a current
// source/license/audience lease and independent per-chunk hash verification.
func (s *Store) ReadVisualRange(ctx context.Context, id domain.ImageVideoStageIdentity, start, length int64) ([]byte, error) {
	if s == nil || s.root == nil || start < 0 || length < 1 || length > domain.MaxRangeBytes+2*domain.ChunkBytes {
		return nil, domain.ErrInvalid
	}
	object, _, _, e := visualNames(id)
	if e != nil {
		return nil, e
	}
	if revoked, e := s.VisualTombstoned(ctx, id); e != nil || revoked {
		return nil, domain.ErrRevoked
	}
	f, e := s.root.Open(object)
	if e != nil {
		return nil, domain.ErrUnavailable
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil || !info.Mode().IsRegular() || info.Size() > domain.MaxGeneratedVisualBytes || start > info.Size()-length {
		return nil, domain.ErrRange
	}
	body := make([]byte, length)
	if _, e = f.ReadAt(body, start); e != nil {
		return nil, domain.ErrUnavailable
	}
	if revoked, e := s.VisualTombstoned(ctx, id); e != nil || revoked {
		for i := range body {
			body[i] = 0
		}
		return nil, domain.ErrRevoked
	}
	return body, nil
}

// A process can die after file Sync but before sealing the journal. Recovery
// requires the separately durable actual-response hash/size intent; it cannot
// infer success from a filename or create another external provider call.
func (s *Store) RecoverVisualIntent(ctx context.Context, id domain.ImageVideoStageIdentity, mime, expectedHash string, expectedBytes int64, key []byte) (domain.ImageVideoQuarantineStage, []byte, error) {
	release, lockError := s.lockVisual(ctx, id)
	if lockError != nil {
		return domain.ImageVideoQuarantineStage{}, nil, lockError
	}
	defer release()
	if stage, body, e := s.RecoverVisual(ctx, id, key); e == nil {
		if stage.DeclaredMIME != mime || stage.Object.ContentHash != expectedHash || stage.Object.Bytes != expectedBytes {
			for i := range body {
				body[i] = 0
			}
			return stage, nil, domain.ErrConflict
		}
		return stage, body, nil
	} else if !errors.Is(e, os.ErrNotExist) {
		return domain.ImageVideoQuarantineStage{}, nil, e
	}
	var stage domain.ImageVideoQuarantineStage
	if expectedBytes < 1 || expectedBytes > domain.MaxGeneratedVisualBytes || len(key) < 32 || len(key) > 64 || (mime != "image/png" && mime != "image/jpeg" && mime != "video/mp4" && mime != "video/webm") {
		return stage, nil, domain.ErrInvalid
	}
	object, journal, _, e := visualNames(id)
	if e != nil {
		return stage, nil, e
	}
	if erased, e := s.VisualTombstoned(ctx, id); e != nil || erased {
		return stage, nil, domain.ErrRevoked
	}
	f, e := s.root.Open(object)
	if e != nil {
		return stage, nil, e
	}
	body, e := io.ReadAll(io.LimitReader(f, expectedBytes+1))
	_ = f.Close()
	if e != nil || int64(len(body)) != expectedBytes || sum(body) != expectedHash {
		for i := range body {
			body[i] = 0
		}
		return stage, nil, domain.ErrConflict
	}
	h, e := codec.ImageVideoIdentityHash(id)
	if e != nil {
		for i := range body {
			body[i] = 0
		}
		return stage, nil, e
	}
	stage = domain.ImageVideoQuarantineStage{Identity: id, IdentityHash: h, DeclaredMIME: mime, Object: domain.StoredObject{ObjectVersionID: object, ContentHash: expectedHash, Bytes: expectedBytes, ChunkHashes: []string{}}}
	for at := int64(0); at < expectedBytes; at += domain.ChunkBytes {
		end := at + domain.ChunkBytes
		if end > expectedBytes {
			end = expectedBytes
		}
		stage.Object.ChunkHashes = append(stage.Object.ChunkHashes, sum(body[at:end]))
	}
	raw, _ := json.Marshal(visualEnvelope{Stage: stage, Proof: visualProof(stage, key)})
	f, e = s.root.OpenFile(journal, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if errors.Is(e, os.ErrExist) {
		for i := range body {
			body[i] = 0
		}
		return s.RecoverVisualIntent(ctx, id, mime, expectedHash, expectedBytes, key)
	}
	if e != nil {
		for i := range body {
			body[i] = 0
		}
		return stage, nil, e
	}
	_, e = f.Write(raw)
	if e == nil {
		e = f.Sync()
	}
	closed := f.Close()
	if e == nil {
		e = closed
	}
	if e != nil {
		for i := range body {
			body[i] = 0
		}
		return stage, nil, e
	}
	if erased, e := s.VisualTombstoned(ctx, id); e != nil || erased {
		for i := range body {
			body[i] = 0
		}
		return stage, nil, domain.ErrRevoked
	}
	return stage, body, nil
}
func (s *Store) EraseVisual(ctx context.Context, id domain.ImageVideoStageIdentity) error {
	release, lockError := s.lockVisual(ctx, id)
	if lockError != nil {
		return lockError
	}
	defer release()
	if s == nil || s.root == nil {
		return domain.ErrUnavailable
	}
	if e := ctx.Err(); e != nil {
		return e
	}
	object, journal, tombstone, e := visualNames(id)
	if e != nil {
		return e
	}
	f, e := s.root.OpenFile(tombstone, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e == nil {
		_, e = f.Write([]byte("permanent visual call tombstone"))
		if e == nil {
			e = f.Sync()
		}
		closed := f.Close()
		if e == nil {
			e = closed
		}
	}
	if e != nil && !errors.Is(e, os.ErrExist) {
		return e
	}
	for _, name := range []string{object, journal} {
		if e = s.root.Remove(name); e != nil && !errors.Is(e, os.ErrNotExist) {
			return e
		}
	}
	return nil
}
func (s *Store) AcknowledgeVisual(ctx context.Context, id domain.ImageVideoStageIdentity) error {
	if s == nil || s.root == nil {
		return domain.ErrUnavailable
	}
	if e := ctx.Err(); e != nil {
		return e
	}
	_, journal, _, e := visualNames(id)
	if e != nil {
		return e
	}
	e = s.root.Remove(journal)
	if errors.Is(e, os.ErrNotExist) {
		return nil
	}
	return e
}

func (s *Store) VerifyVisualErased(ctx context.Context, id domain.ImageVideoStageIdentity) error {
	release, e := s.lockVisual(ctx, id)
	if e != nil {
		return e
	}
	defer release()
	object, journal, _, e := visualNames(id)
	if e != nil {
		return e
	}
	erased, e := s.VisualTombstoned(ctx, id)
	if e != nil {
		return e
	}
	if !erased {
		return domain.ErrConflict
	}
	for _, name := range []string{object, journal} {
		f, e := s.root.Open(name)
		if e == nil {
			f.Close()
			return domain.ErrConflict
		}
		if !errors.Is(e, os.ErrNotExist) {
			return e
		}
	}
	return nil
}
