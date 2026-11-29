package facade

import (
	"encoding/binary"
)

// Bound duration from actual encoded container/frame structure, never a client
// claim, provider header or filename. This is not an audio decode/quality test.
func playerMediaAudioDuration(b []byte, mime string) (uint64, error) {
	if mime == "audio/wav" {
		if len(b) < 44 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WAVE" || uint64(binary.LittleEndian.Uint32(b[4:8]))+8 != uint64(len(b)) {
			return 0, ErrPlayerMediaInvalid
		}
		var rate, block, data uint64
		format, seenData := false, false
		off := 12
		for off+8 <= len(b) {
			n := int(binary.LittleEndian.Uint32(b[off+4 : off+8]))
			start := off + 8
			if n < 0 || start > len(b)-n {
				return 0, ErrPlayerMediaInvalid
			}
			switch string(b[off : off+4]) {
			case "fmt ":
				if format || n < 16 {
					return 0, ErrPlayerMediaInvalid
				}
				kind := binary.LittleEndian.Uint16(b[start : start+2])
				channels := uint64(binary.LittleEndian.Uint16(b[start+2 : start+4]))
				sample := uint64(binary.LittleEndian.Uint32(b[start+4 : start+8]))
				rate = uint64(binary.LittleEndian.Uint32(b[start+8 : start+12]))
				block = uint64(binary.LittleEndian.Uint16(b[start+12 : start+14]))
				bits := uint64(binary.LittleEndian.Uint16(b[start+14 : start+16]))
				if kind != 1 || channels < 1 || channels > 2 || sample < 8000 || sample > 192000 || (bits != 8 && bits != 16 && bits != 24 && bits != 32) || block != channels*bits/8 || rate != sample*block {
					return 0, ErrPlayerMediaInvalid
				}
				format = true
			case "data":
				if seenData {
					return 0, ErrPlayerMediaInvalid
				}
				seenData = true
				data = uint64(n)
			}
			off = start + n + (n % 2)
			if off > len(b) {
				return 0, ErrPlayerMediaInvalid
			}
		}
		if off != len(b) || !format || data == 0 || block == 0 || data%block != 0 {
			return 0, ErrPlayerMediaInvalid
		}
		return (data*1000 + rate - 1) / rate, nil
	}
	if mime != "audio/mpeg" {
		return 0, ErrPlayerMediaInvalid
	}
	offset := 0
	if len(b) >= 10 && string(b[:3]) == "ID3" {
		if b[6]&128 != 0 || b[7]&128 != 0 || b[8]&128 != 0 || b[9]&128 != 0 {
			return 0, ErrPlayerMediaInvalid
		}
		size := (int(b[6]) << 21) | (int(b[7]) << 14) | (int(b[8]) << 7) | int(b[9])
		if size > 1024*1024 {
			return 0, ErrPlayerMediaInvalid
		}
		offset = 10 + size
		if b[5]&16 != 0 {
			offset += 10
		}
	}
	var nanos uint64
	frames := 0
	for offset < len(b) {
		if len(b)-offset == 128 && string(b[offset:offset+3]) == "TAG" {
			offset += 128
			break
		}
		if offset > len(b)-4 {
			return 0, ErrPlayerMediaInvalid
		}
		h := binary.BigEndian.Uint32(b[offset : offset+4])
		if h&0xffe00000 != 0xffe00000 {
			return 0, ErrPlayerMediaInvalid
		}
		version := (h >> 19) & 3
		layer := (h >> 17) & 3
		index := (h >> 12) & 15
		sampleIndex := (h >> 10) & 3
		padding := (h >> 9) & 1
		if version == 1 || layer != 1 || index == 0 || index == 15 || sampleIndex == 3 {
			return 0, ErrPlayerMediaInvalid
		}
		rates := []uint64{44100, 48000, 32000}
		sample := rates[sampleIndex]
		bitrates := []uint64{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320}
		factor, samples := uint64(144), uint64(1152)
		if version != 3 {
			bitrates = []uint64{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160}
			factor, samples = 72, 576
			sample /= 2
			if version == 0 {
				sample /= 2
			}
		}
		length := factor*bitrates[index]*1000/sample + uint64(padding)
		if length < 4 || length > uint64(len(b)-offset) {
			return 0, ErrPlayerMediaInvalid
		}
		offset += int(length)
		nanos += (samples*1000000000 + sample - 1) / sample
		frames++
		if frames > 50000 || nanos > 120000000000 {
			return 0, ErrPlayerMediaInvalid
		}
	}
	if frames == 0 || offset != len(b) {
		return 0, ErrPlayerMediaInvalid
	}
	return (nanos + 999999) / 1000000, nil
}
