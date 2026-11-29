package domain

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestGeneratedImageRequiresActualCompleteDecode(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 256, 256))
	img.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	var b bytes.Buffer
	if e := png.Encode(&b, img); e != nil {
		t.Fatal(e)
	}
	raw := b.Bytes()
	proof, e := ProbeGeneratedImage("image/png", raw)
	if e != nil || proof.Width != 256 || proof.Height != 256 || proof.ByteSize != uint64(len(raw)) || proof.Frames != 1 || proof.ProbeKind != "core_static_image_decode_v1" {
		t.Fatalf("actual PNG probe failed: %+v %v", proof, e)
	}
	if _, e = ProbeGeneratedImage("image/jpeg", raw); e == nil {
		t.Fatal("declared JPEG trusted over actual PNG bytes")
	}
	// IHDR survives; truncating compressed pixels must still fail full decode.
	if _, e = ProbeGeneratedImage("image/png", raw[:len(raw)/2]); e == nil {
		t.Fatal("header-only image accepted")
	}
	damaged := bytes.Clone(raw)
	damaged[len(damaged)/2] ^= 1
	if _, e = ProbeGeneratedImage("image/png", damaged); e == nil {
		t.Fatal("corrupted pixel stream accepted")
	}
}
func TestGeneratedVideoEvidenceCannotBeSupplierDeclaration(t *testing.T) {
	b := ImageVideoProbeBudget{MaxWidth: 512, MaxHeight: 512, MaxFrames: 24, MaxDurationMs: 1000, MaxDecodedPixels: 512 * 512 * 24}
	e := ImageVideoByteEvidence{MIME: "video/mp4", ContentHash: "sha256:not-trusted", ByteSize: 10, Width: 512, Height: 512, Frames: 24, DurationMs: 1000, ProbeKind: "provider_declared", DurationEvidenceKind: "container_only"}
	if ValidateGeneratedVideoEvidence(e, e.MIME, e.ContentHash, e.ByteSize, b) == nil {
		t.Fatal("provider declaration substituted for actual frame decoding")
	}
}
