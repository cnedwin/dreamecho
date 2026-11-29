package domain

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
)

const MaxGeneratedVisualBytes = 16 * 1024 * 1024
const MaxGeneratedImagePixels = 4 * 1024 * 1024
const MaxGeneratedImageSide = 2048

var ErrGeneratedVideoProbeRequired = errors.New("generated video requires a configured bounded actual-byte decoder probe")

// The evidence is computed by Core from the actual bytes. It is never accepted
// from a provider/client MIME, extension, signed claim or remote media URL.
type ImageVideoByteEvidence struct {
	MIME                 string `json:"mimeType"`
	ContentHash          string `json:"contentHash"`
	ByteSize             uint64 `json:"byteSize"`
	Width                uint32 `json:"width"`
	Height               uint32 `json:"height"`
	Frames               uint64 `json:"frames"`
	DurationMs           uint64 `json:"durationMs"`
	ProbeKind            string `json:"probeKind"`
	DurationEvidenceKind string `json:"durationEvidenceKind"`
}

func ProbeGeneratedImage(mime string, body []byte) (ImageVideoByteEvidence, error) {
	var out ImageVideoByteEvidence
	if len(body) < 1 || len(body) > MaxGeneratedVisualBytes || (mime != "image/png" && mime != "image/jpeg") || !MatchesMediaType(mime, body) {
		return out, ErrInvalid
	}
	if e := ValidateImageDecodeBudget(mime, body); e != nil {
		return out, e
	}
	config, format, e := image.DecodeConfig(bytes.NewReader(body))
	if e != nil || config.Width < 1 || config.Height < 1 || config.Width > MaxGeneratedImageSide || config.Height > MaxGeneratedImageSide || uint64(config.Width)*uint64(config.Height) > MaxGeneratedImagePixels {
		return out, ErrDecodeBudget
	}
	if mime == "image/png" && format != "png" || mime == "image/jpeg" && format != "jpeg" {
		return out, ErrInvalid
	}
	decoded, decodedFormat, e := image.Decode(bytes.NewReader(body))
	if e != nil || decoded == nil || decodedFormat != format {
		return out, ErrInvalid
	}
	bounds := decoded.Bounds()
	if bounds.Dx() != config.Width || bounds.Dy() != config.Height {
		return out, ErrInvalid
	}
	sum := sha256.Sum256(body)
	return ImageVideoByteEvidence{MIME: mime, ContentHash: "sha256:" + hex.EncodeToString(sum[:]), ByteSize: uint64(len(body)), Width: uint32(config.Width), Height: uint32(config.Height), Frames: 1, DurationMs: 0, ProbeKind: "core_static_image_decode_v1", DurationEvidenceKind: "not_applicable"}, nil
}

// A video adapter must return evidence after decoding this exact bounded byte
// slice. Missing adapters fail closed; structural container claims alone never
// become decoded-frame evidence or a fabricated duration.
type ImageVideoProbeBudget struct {
	MaxWidth         uint32
	MaxHeight        uint32
	MaxFrames        uint64
	MaxDurationMs    uint64
	MaxDecodedPixels uint64
}

func ValidateGeneratedVideoEvidence(e ImageVideoByteEvidence, mime, hash string, byteSize uint64, b ImageVideoProbeBudget) error {
	if e.MIME != mime || e.ContentHash != hash || e.ByteSize != byteSize || byteSize < 1 || byteSize > MaxGeneratedVisualBytes || (mime != "video/mp4" && mime != "video/webm") || e.ProbeKind != "core_video_decode_v1" || e.DurationEvidenceKind != "decoded_pts_and_frame_count_v1" || e.Width < 1 || e.Height < 1 || e.Frames < 1 || e.DurationMs < 1 || b.MaxWidth < 1 || b.MaxHeight < 1 || b.MaxFrames < 1 || b.MaxDurationMs < 1 || b.MaxDecodedPixels < 1 || e.Width > b.MaxWidth || e.Height > b.MaxHeight || e.Frames > b.MaxFrames || e.DurationMs > b.MaxDurationMs {
		return ErrGeneratedVideoProbeRequired
	}
	pixels := uint64(e.Width) * uint64(e.Height)
	if pixels > b.MaxDecodedPixels || e.Frames > b.MaxDecodedPixels/pixels {
		return ErrDecodeBudget
	}
	return nil
}
