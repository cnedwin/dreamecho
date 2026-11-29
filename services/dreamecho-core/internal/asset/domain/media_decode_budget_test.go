package domain

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"testing"
)

func TestMediaBudgetUsesActualImageDimensions(t *testing.T) {
	for _, mime := range []string{"image/png", "image/jpeg"} {
		var b bytes.Buffer
		img := image.NewRGBA(image.Rect(0, 0, MaxImageEdge+1, 1))
		if mime == "image/png" {
			if e := png.Encode(&b, img); e != nil {
				t.Fatal(e)
			}
		} else {
			if e := jpeg.Encode(&b, img, nil); e != nil {
				t.Fatal(e)
			}
		}
		if e := ValidateImageDecodeBudget(mime, b.Bytes()); !errors.Is(e, ErrDecodeBudget) {
			t.Fatalf("oversized %s config accepted: %v", mime, e)
		}
		b.Reset()
		if e := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 2, 2))); e != nil {
			t.Fatal(e)
		}
		if e := ValidateImageDecodeBudget("image/png", b.Bytes()); e != nil {
			t.Fatal("bounded real PNG rejected", e)
		}
	}
}

func TestAnimatedOrUnprobedImageDoesNotPassByMagic(t *testing.T) {
	for _, mime := range []string{"image/webp", "image/gif"} {
		if e := ValidateImageDecodeBudget(mime, []byte("a valid byte magic would not be a frame budget")); !errors.Is(e, ErrProbeRequired) {
			t.Fatal(mime, e)
		}
	}
	var b bytes.Buffer
	if e := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 2, 2))); e != nil {
		t.Fatal(e)
	}
	// Insert a real animation-control chunk at the required pre-IDAT boundary.
	// CRC is irrelevant to refusal: any animation needs a separate frame probe.
	raw := b.Bytes()
	chunk := make([]byte, 20)
	binary.BigEndian.PutUint32(chunk, 8)
	copy(chunk[4:8], "acTL")
	animated := append(append(append([]byte{}, raw[:33]...), chunk...), raw[33:]...)
	if e := ValidateImageDecodeBudget("image/png", animated); !errors.Is(e, ErrProbeRequired) {
		t.Fatal("animation control bypassed probe", e)
	}
	if e := ValidateImageDecodeBudget("image/png", []byte{137, 80, 78, 71, 13, 10, 26, 10}); e == nil {
		t.Fatal("magic-only invalid PNG accepted")
	}
}
