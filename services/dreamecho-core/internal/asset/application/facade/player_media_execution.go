package facade

import (
	"bytes"
	"context"
	"encoding/json"

	"dreamecho.local/core/internal/asset/domain"
	"dreamecho.local/core/internal/asset/ports"
)

type GeneratedStage = domain.GeneratedStage
type GeneratedCommit = domain.GeneratedCommit
type GeneratedService struct {
	objects    ports.GeneratedObjectStore
	repository ports.GeneratedRepository
	validator  Validator
	key        []byte
}

func NewGeneratedService(objects ports.GeneratedObjectStore, repository ports.GeneratedRepository, validator Validator, key []byte) (*GeneratedService, error) {
	if objects == nil || repository == nil || validator == nil || len(key) < 32 {
		return nil, ErrUnavailable
	}
	return &GeneratedService{objects: objects, repository: repository, validator: validator, key: bytes.Clone(key)}, nil
}
func (g *GeneratedService) Stage(ctx context.Context, s GeneratedStage, b []byte) (GeneratedStage, error) {
	if g == nil || len(b) == 0 || len(b) > 16*1024*1024 || (s.MIME != "audio/wav" && s.MIME != "audio/mpeg") || !domain.MatchesMediaType(s.MIME, b) || s.DurationMs < 1 || s.DurationMs > 120000 || s.Object.ContentHash != digest(b) {
		return GeneratedStage{}, ErrInvalid
	}
	return g.objects.StageGenerated(ctx, s, b, g.key)
}
func (g *GeneratedService) Recover(ctx context.Context, s GeneratedStage) (GeneratedStage, error) {
	if g == nil {
		return s, ErrUnavailable
	}
	return g.objects.RecoverGenerated(ctx, s, g.key)
}
func (g *GeneratedService) Release(ctx context.Context, s GeneratedStage) error {
	if g == nil {
		return ErrUnavailable
	}
	return g.objects.ReleaseGenerated(ctx, s)
}
func (g *GeneratedService) Acknowledge(ctx context.Context, s GeneratedStage) error {
	if g == nil {
		return ErrUnavailable
	}
	return g.objects.AcknowledgeGenerated(ctx, s)
}
func (g *GeneratedService) Commit(ctx context.Context, c GeneratedCommit) (ImportReceipt, string, error) {
	if g == nil || g.repository == nil || !typed(c.OperationID, "perfop") || !typed(c.TaskID, "job") || !typed(c.ClaimID, "claim") || !typed(c.SourceID, "source") || !typed(c.ManifestID, "manifest") || !typed(c.LicensorPrincipalID, "principal") || !typed(c.OriginalLicenseID, "license") || !hashPattern.MatchString(c.OriginalLicenseVersion) || !hashPattern.MatchString(c.TextHash) || c.Stage.OperationID != c.OperationID || c.Stage.DurationMs < 1 || c.Stage.DurationMs > 120000 || c.SourceRevision < 1 || g.validator.Validate("#/$defs/SourceManifest", c.SourceManifest) != nil || g.validator.Validate("#/$defs/OutputAudience", c.Audience) != nil {
		return ImportReceipt{}, "", ErrInvalid
	}
	return g.repository.CommitGenerated(ctx, c)
}
func GeneratedPayload(asset Reference, manifest json.RawMessage, provenance, mime string, duration, byteSize uint64, call, request, voice, text string) ([]byte, error) {
	v := map[string]any{"kind": "media", "asset": asset, "sourceManifest": manifest, "licenseProvenanceHash": provenance, "mimeType": mime, "durationMs": duration, "byteSize": byteSize, "providerCallId": call, "requestHash": request, "voiceGrantId": voice, "textHash": text}
	b, e := json.Marshal(v)
	if e != nil {
		return nil, e
	}
	b, e = jsonCanonicalBytes(b)
	return b, e
}
func jsonCanonicalBytes(b []byte) ([]byte, error) {
	var v any
	if json.Unmarshal(b, &v) != nil {
		return nil, ErrInvalid
	}
	s, e := canonical(v)
	return []byte(s), e
}
