package domain

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"strings"
)

const MaxImageEdge = 4096
const MaxImagePixels = 16 * 1024 * 1024
const MaxImageProbeBytes = 1024 * 1024

var ErrDecodeBudget = errors.New("image exceeds its decoded pixel budget")
var ErrProbeRequired = errors.New("bounded decoder probe required for this media format")

// Image headers are decoded without allocating their pixel raster. Animated
// formats need an installed frame/aggregate-pixel probe, not byte magic alone.
func ValidateImageDecodeBudget(mime string, prefix []byte) error {
	if !strings.HasPrefix(mime, "image/") {
		return nil
	}
	if mime != "image/png" && mime != "image/jpeg" {
		return ErrProbeRequired
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(prefix))
	if err != nil || (mime == "image/png" && format != "png") || (mime == "image/jpeg" && format != "jpeg") {
		return ErrInvalid
	}
	if config.Width < 1 || config.Height < 1 || config.Width > MaxImageEdge || config.Height > MaxImageEdge || uint64(config.Width)*uint64(config.Height) > MaxImagePixels {
		return ErrDecodeBudget
	}
	if mime == "image/png" {
		return validateStaticPNGPrefix(prefix)
	}
	return nil
}

func validateStaticPNGPrefix(prefix []byte) error {
	// W3C PNG3 requires acTL before IDAT; an out-of-order animation is invalid.
	// https://www.w3.org/TR/png-3/ (chunk ordering / APNG recognition).
	// DecodeConfig verified the PNG signature and IHDR. Inspect real chunk
	// boundaries, never string-search compressed bytes for animation markers.
	for offset, chunks := uint64(8), 0; chunks < 4096; chunks++ {
		if offset+8 > uint64(len(prefix)) {
			return ErrProbeRequired
		}
		size := uint64(binary.BigEndian.Uint32(prefix[offset : offset+4]))
		kind := string(prefix[offset+4 : offset+8])
		switch kind {
		case "acTL", "fcTL", "fdAT":
			return ErrProbeRequired
		case "IDAT":
			return nil
		case "IEND":
			return ErrInvalid
		}
		next := offset + 12 + size
		if next > uint64(len(prefix)) || next > MaxImageProbeBytes {
			return ErrProbeRequired
		}
		offset = next
	}
	return ErrProbeRequired
}
