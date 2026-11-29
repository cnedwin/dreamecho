package videoprobe

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"dreamecho.local/core/internal/asset/domain"
	"dreamecho.local/core/internal/asset/ports"
)

// No binary is discovered, downloaded, installed or run by default. An operator
// must provision a trusted licensed ffprobe binary and its exact SHA-256. It is
// executed directly, never through a shell, with no provider/session secrets.
type Config struct {
	ExecutablePath, ExecutableHash string
	Timeout                        time.Duration
}
type Probe struct {
	executable string
	timeout    time.Duration
}

var _ ports.ImageVideoActualProbe = (*Probe)(nil)

func New(c Config) (*Probe, error) {
	if !platformVideoProbeSupported() || !filepath.IsAbs(c.ExecutablePath) || c.ExecutableHash == "" || c.Timeout < time.Second || c.Timeout > 15*time.Second {
		return nil, domain.ErrGeneratedVideoProbeRequired
	}
	resolved, e := filepath.EvalSymlinks(c.ExecutablePath)
	if e != nil {
		return nil, domain.ErrGeneratedVideoProbeRequired
	}
	if strings.ToLower(filepath.Base(resolved)) != "ffprobe.exe" {
		return nil, domain.ErrGeneratedVideoProbeRequired
	}
	f, e := os.Open(resolved)
	if e != nil {
		return nil, domain.ErrGeneratedVideoProbeRequired
	}
	defer f.Close()
	stat, e := f.Stat()
	if e != nil || !stat.Mode().IsRegular() || stat.Size() < 1 || stat.Size() > 256*1024*1024 {
		return nil, domain.ErrGeneratedVideoProbeRequired
	}
	h := sha256.New()
	if _, e = io.Copy(h, io.LimitReader(f, 256*1024*1024+1)); e != nil || "sha256:"+hex.EncodeToString(h.Sum(nil)) != c.ExecutableHash {
		return nil, domain.ErrGeneratedVideoProbeRequired
	}
	return &Probe{resolved, c.Timeout}, nil
}

type probeStream struct {
	Index     uint32 `json:"index"`
	CodecType string `json:"codec_type"`
	CodecName string `json:"codec_name"`
	Width     uint32 `json:"width"`
	Height    uint32 `json:"height"`
	Frames    string `json:"nb_read_frames"`
	Duration  string `json:"duration"`
}
type probeFrame struct {
	Type     string `json:"media_type"`
	Width    uint32 `json:"width"`
	Height   uint32 `json:"height"`
	PTS      string `json:"best_effort_timestamp_time"`
	Duration string `json:"duration_time"`
}

func frameSeconds(value string, positive bool) (*big.Rat, error) {
	if len(value) < 1 || len(value) > 32 {
		return nil, domain.ErrGeneratedVideoProbeRequired
	}
	for _, c := range value {
		if !(c >= '0' && c <= '9' || c == '.') {
			return nil, domain.ErrGeneratedVideoProbeRequired
		}
	}
	r, ok := new(big.Rat).SetString(value)
	if !ok || r.Sign() < 0 || positive && r.Sign() == 0 {
		return nil, domain.ErrGeneratedVideoProbeRequired
	}
	return r, nil
}
func decodedTimeline(frames []probeFrame) (uint64, error) {
	if len(frames) < 1 || len(frames) > 240 {
		return 0, domain.ErrDecodeBudget
	}
	tolerance := big.NewRat(1, 1000)
	var first, previousEnd, previousPTS *big.Rat
	for _, frame := range frames {
		pts, e := frameSeconds(frame.PTS, false)
		if e != nil {
			return 0, e
		}
		length, e := frameSeconds(frame.Duration, true)
		if e != nil {
			return 0, e
		}
		if first == nil {
			first = new(big.Rat).Set(pts)
			if first.Cmp(tolerance) > 0 {
				return 0, domain.ErrGeneratedVideoProbeRequired
			}
		} else {
			if pts.Cmp(previousPTS) <= 0 {
				return 0, domain.ErrGeneratedVideoProbeRequired
			}
			gap := new(big.Rat).Sub(pts, previousEnd)
			if gap.Sign() < 0 {
				gap.Neg(gap)
			}
			if gap.Cmp(tolerance) > 0 {
				return 0, domain.ErrGeneratedVideoProbeRequired
			}
		}
		previousPTS = pts
		previousEnd = new(big.Rat).Add(pts, length)
	}
	span := new(big.Rat).Sub(previousEnd, first)
	span.Mul(span, big.NewRat(1000, 1))
	n := new(big.Int).Quo(span.Num(), span.Denom())
	if new(big.Int).Mod(span.Num(), span.Denom()).Sign() != 0 {
		n.Add(n, big.NewInt(1))
	}
	if !n.IsUint64() || n.Sign() <= 0 {
		return 0, domain.ErrGeneratedVideoProbeRequired
	}
	return n.Uint64(), nil
}

type probeJSON struct {
	Streams []probeStream `json:"streams"`
	Frames  []probeFrame  `json:"frames"`
	Format  struct {
		Name     string `json:"format_name"`
		Duration string `json:"duration"`
	} `json:"format"`
}

func parseProbe(raw []byte) (probeJSON, error) {
	var value probeJSON
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&value) != nil || len(value.Streams) < 1 || len(value.Streams) > 2 {
		return value, domain.ErrGeneratedVideoProbeRequired
	}
	var extra any
	if !errors.Is(d.Decode(&extra), io.EOF) {
		return value, domain.ErrGeneratedVideoProbeRequired
	}
	return value, nil
}
func durationMillis(value string) (uint64, error) {
	if len(value) < 1 || len(value) > 32 {
		return 0, domain.ErrGeneratedVideoProbeRequired
	}
	for _, c := range value {
		if !(c >= '0' && c <= '9' || c == '.') {
			return 0, domain.ErrGeneratedVideoProbeRequired
		}
	}
	r, ok := new(big.Rat).SetString(value)
	if !ok || r.Sign() <= 0 {
		return 0, domain.ErrGeneratedVideoProbeRequired
	}
	r.Mul(r, big.NewRat(1000, 1))
	n := new(big.Int).Quo(r.Num(), r.Denom())
	if new(big.Int).Mod(r.Num(), r.Denom()).Sign() != 0 {
		n.Add(n, big.NewInt(1))
	}
	if !n.IsUint64() {
		return 0, domain.ErrGeneratedVideoProbeRequired
	}
	return n.Uint64(), nil
}
func videoStream(v probeJSON, mime string, b domain.ImageVideoProbeBudget) (probeStream, error) {
	var video probeStream
	n := 0
	// This first supported path is silent video only. Audio stays an independent
	// verified TTS asset; an unprobed additional stream cannot ride this evidence.
	for _, s := range v.Streams {
		if s.CodecType != "video" {
			return video, domain.ErrGeneratedVideoProbeRequired
		}
		n++
		video = s
	}
	if n != 1 || video.Width < 1 || video.Height < 1 || video.Width > b.MaxWidth || video.Height > b.MaxHeight || uint64(video.Width)*uint64(video.Height) > b.MaxDecodedPixels {
		return video, domain.ErrDecodeBudget
	}
	if mime == "video/mp4" {
		if !strings.Contains(v.Format.Name, "mp4") || video.CodecName != "h264" {
			return video, domain.ErrGeneratedVideoProbeRequired
		}
	} else if mime == "video/webm" {
		if !strings.Contains(v.Format.Name, "webm") || video.CodecName != "vp9" {
			return video, domain.ErrGeneratedVideoProbeRequired
		}
	} else {
		return video, domain.ErrGeneratedVideoProbeRequired
	}
	return video, nil
}
func (p *Probe) ProbeVideo(ctx context.Context, mime string, body []byte, b domain.ImageVideoProbeBudget) (domain.ImageVideoByteEvidence, error) {
	var out domain.ImageVideoByteEvidence
	if p == nil || len(body) < 1 || len(body) > domain.MaxGeneratedVisualBytes || !domain.MatchesMediaType(mime, body) || b.MaxWidth < 1 || b.MaxWidth > 1280 || b.MaxHeight < 1 || b.MaxHeight > 720 || b.MaxFrames < 1 || b.MaxFrames > 240 || b.MaxDurationMs < 1 || b.MaxDurationMs > 8000 || b.MaxDecodedPixels < 1 || b.MaxDecodedPixels > 1280*720*240 {
		return out, domain.ErrGeneratedVideoProbeRequired
	}
	limited, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()
	args := []string{"-v", "error", "-hide_banner", "-threads", "1", "-protocol_whitelist", "pipe", "-show_entries", "stream=index,codec_type,codec_name,width,height,nb_read_frames,duration:format=format_name,duration", "-of", "json", "-i", "pipe:0"}
	raw, e := runBoundedVideoProbe(limited, p.executable, args, body)
	if e != nil {
		return out, e
	}
	metadata, e := parseProbe(raw)
	if e != nil {
		return out, e
	}
	stream, e := videoStream(metadata, mime, b)
	if e != nil {
		return out, e
	}
	duration, e := durationMillis(metadata.Format.Duration)
	if e != nil || duration > b.MaxDurationMs {
		return out, domain.ErrDecodeBudget
	}
	// Counting decoded frames is a second, separately contained pass after the
	// actual stream dimensions/codecs/duration passed the strict preflight budget.
	decodeArgs := []string{"-count_frames", "-show_frames", "-select_streams", "v:0"}
	for index, arg := range args {
		if index > 0 && args[index-1] == "-show_entries" {
			decodeArgs = append(decodeArgs, arg+":frame=media_type,width,height,best_effort_timestamp_time,duration_time:frame_side_data=")
		} else {
			decodeArgs = append(decodeArgs, arg)
		}
	}
	raw, e = runBoundedVideoProbe(limited, p.executable, decodeArgs, body)
	if e != nil {
		return out, e
	}
	decoded, e := parseProbe(raw)
	if e != nil {
		return out, e
	}
	actual, e := videoStream(decoded, mime, b)
	if e != nil || actual.Index != stream.Index || actual.Width != stream.Width || actual.Height != stream.Height || decoded.Format.Name != metadata.Format.Name {
		return out, domain.ErrGeneratedVideoProbeRequired
	}
	frames, e := strconv.ParseUint(actual.Frames, 10, 64)
	if e != nil || frames < 1 || frames > b.MaxFrames || uint64(len(decoded.Frames)) != frames {
		return out, domain.ErrDecodeBudget
	}
	var decodedPixels uint64
	for _, frame := range decoded.Frames {
		if frame.Type != "video" || frame.Width != actual.Width || frame.Height != actual.Height || frame.Width > b.MaxWidth || frame.Height > b.MaxHeight {
			return out, domain.ErrDecodeBudget
		}
		pixels := uint64(frame.Width) * uint64(frame.Height)
		if pixels > b.MaxDecodedPixels-decodedPixels {
			return out, domain.ErrDecodeBudget
		}
		decodedPixels += pixels
	}
	again, e := durationMillis(decoded.Format.Duration)
	if e != nil || again != duration {
		return out, domain.ErrGeneratedVideoProbeRequired
	}
	measured, e := decodedTimeline(decoded.Frames)
	if e != nil || measured > b.MaxDurationMs {
		return out, domain.ErrGeneratedVideoProbeRequired
	}
	if measured > duration+1 || duration > measured+1 {
		return out, domain.ErrGeneratedVideoProbeRequired
	}
	sum := sha256.Sum256(body)
	out = domain.ImageVideoByteEvidence{MIME: mime, ContentHash: "sha256:" + hex.EncodeToString(sum[:]), ByteSize: uint64(len(body)), Width: actual.Width, Height: actual.Height, Frames: frames, DurationMs: measured, ProbeKind: "core_video_decode_v1", DurationEvidenceKind: "decoded_pts_and_frame_count_v1"}
	if e = domain.ValidateGeneratedVideoEvidence(out, mime, out.ContentHash, uint64(len(body)), b); e != nil {
		return domain.ImageVideoByteEvidence{}, e
	}
	return out, nil
}
