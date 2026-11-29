package facade

import (
	"bytes"
	"context"

	"dreamecho.local/core/internal/asset/domain"
	"dreamecho.local/core/internal/asset/ports"
)

type ImageVideoStageIdentity = domain.ImageVideoStageIdentity
type ImageVideoQuarantineStage = domain.ImageVideoQuarantineStage
type ImageVideoByteEvidence = domain.ImageVideoByteEvidence
type ImageVideoProbeBudget = domain.ImageVideoProbeBudget
type ImageVideoAssetStageService struct {
	objects ports.ImageVideoQuarantineStore
	video   ports.ImageVideoActualProbe
	key     []byte
	slots   chan struct{}
}

func NewImageVideoAssetStageService(objects ports.ImageVideoQuarantineStore, video ports.ImageVideoActualProbe, key []byte) (*ImageVideoAssetStageService, error) {
	if objects == nil || len(key) < 32 || len(key) > 64 {
		return nil, ErrUnavailable
	}
	return &ImageVideoAssetStageService{objects: objects, video: video, key: bytes.Clone(key), slots: make(chan struct{}, 2)}, nil
}
func (s *ImageVideoAssetStageService) SupportsVideo() bool { return s != nil && s.video != nil }
func (s *ImageVideoAssetStageService) Quarantine(ctx context.Context, id ImageVideoStageIdentity, mime string, body []byte) (ImageVideoQuarantineStage, error) {
	if s == nil {
		return ImageVideoQuarantineStage{}, ErrUnavailable
	}
	return s.objects.StageVisual(ctx, id, mime, body, s.key)
}
func (s *ImageVideoAssetStageService) Recover(ctx context.Context, id ImageVideoStageIdentity, mime, hash string, n int64) (ImageVideoQuarantineStage, []byte, error) {
	if s == nil {
		return ImageVideoQuarantineStage{}, nil, ErrUnavailable
	}
	return s.objects.RecoverVisualIntent(ctx, id, mime, hash, n, s.key)
}
func (s *ImageVideoAssetStageService) Probe(ctx context.Context, stage ImageVideoQuarantineStage, body []byte, budget ImageVideoProbeBudget) (ImageVideoByteEvidence, error) {
	var out ImageVideoByteEvidence
	if s == nil || int64(len(body)) != stage.Object.Bytes || stage.Object.ContentHash != digest(body) {
		return out, ErrInvalid
	}
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	case <-ctx.Done():
		return out, ctx.Err()
	}
	if erased, e := s.objects.VisualTombstoned(ctx, stage.Identity); e != nil || erased {
		return out, ErrRevoked
	}
	var e error
	if stage.DeclaredMIME == "image/png" || stage.DeclaredMIME == "image/jpeg" {
		out, e = domain.ProbeGeneratedImage(stage.DeclaredMIME, body)
	} else if s.video != nil {
		out, e = s.video.ProbeVideo(ctx, stage.DeclaredMIME, body, budget)
	} else {
		return out, domain.ErrGeneratedVideoProbeRequired
	}
	if e != nil {
		return ImageVideoByteEvidence{}, e
	}
	if out.ContentHash != stage.Object.ContentHash || out.ByteSize != uint64(stage.Object.Bytes) || out.MIME != stage.DeclaredMIME {
		return ImageVideoByteEvidence{}, ErrConflict
	}
	if erased, e := s.objects.VisualTombstoned(ctx, stage.Identity); e != nil || erased {
		return ImageVideoByteEvidence{}, ErrRevoked
	}
	return out, nil
}
func (s *ImageVideoAssetStageService) Erase(ctx context.Context, id ImageVideoStageIdentity) error {
	if s == nil {
		return ErrUnavailable
	}
	if e := s.objects.EraseVisual(ctx, id); e != nil {
		return e
	}
	return s.objects.VerifyVisualErased(ctx, id)
}
func (s *ImageVideoAssetStageService) Acknowledge(ctx context.Context, id ImageVideoStageIdentity) error {
	if s == nil {
		return ErrUnavailable
	}
	return s.objects.AcknowledgeVisual(ctx, id)
}

// ReadVerifiedRange verifies every complete stored chunk touched by a request.
// Its caller remains responsible for current authorization before and after I/O.
func (s *ImageVideoAssetStageService) ReadVerifiedRange(ctx context.Context, stage ImageVideoQuarantineStage, start, length int64) ([]byte, error) {
	if s == nil {
		return nil, ErrUnavailable
	}
	if start < 0 || length < 1 || length > 1024*1024 || start > stage.Object.Bytes-length {
		return nil, ErrInvalid
	}
	first := start / domain.ChunkBytes
	last := (start + length - 1) / domain.ChunkBytes
	if int64(len(stage.Object.ChunkHashes)) != (stage.Object.Bytes+domain.ChunkBytes-1)/domain.ChunkBytes {
		return nil, ErrConflict
	}
	buffer := make([]byte, 0, (last-first+1)*domain.ChunkBytes)
	defer func() {
		for i := range buffer {
			buffer[i] = 0
		}
	}()
	for i := first; i <= last; i++ {
		at := i * domain.ChunkBytes
		n := domain.ChunkBytes
		if n > stage.Object.Bytes-at {
			n = stage.Object.Bytes - at
		}
		part, e := s.objects.ReadVisualRange(ctx, stage.Identity, at, n)
		if e != nil {
			return nil, e
		}
		if int64(len(part)) != n || digest(part) != stage.Object.ChunkHashes[i] {
			for j := range part {
				part[j] = 0
			}
			return nil, ErrConflict
		}
		buffer = append(buffer, part...)
		for j := range part {
			part[j] = 0
		}
	}
	offset := start - first*domain.ChunkBytes
	return bytes.Clone(buffer[offset : offset+length]), nil
}
