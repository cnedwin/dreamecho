package facade

import (
	"encoding/binary"
	"sync"
	"sync/atomic"
	"testing"
)

func mediaPCMFixture() []byte {
	b := make([]byte, 44+32000)
	copy(b, "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(len(b)-8))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1)
	binary.LittleEndian.PutUint16(b[22:], 1)
	binary.LittleEndian.PutUint32(b[24:], 16000)
	binary.LittleEndian.PutUint32(b[28:], 32000)
	binary.LittleEndian.PutUint16(b[32:], 2)
	binary.LittleEndian.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], 32000)
	return b
}
func TestPlayerMediaWAVUsesCompleteBytes(t *testing.T) {
	b := mediaPCMFixture()
	if ms, e := playerMediaAudioDuration(b, "audio/wav"); e != nil || ms != 1000 {
		t.Fatalf("actual PCM byte duration: %d %v", ms, e)
	}
	bad := append(append([]byte{}, b...), 0)
	binary.LittleEndian.PutUint32(bad[4:], uint32(len(bad)-8))
	if _, e := playerMediaAudioDuration(bad, "audio/wav"); e == nil {
		t.Fatal("unparsed tail accepted")
	}
	bad = append(append([]byte{}, b...), []byte("data\x00\x00\x00\x00")...)
	binary.LittleEndian.PutUint32(bad[4:], uint32(len(bad)-8))
	if _, e := playerMediaAudioDuration(bad, "audio/wav"); e == nil {
		t.Fatal("second data chunk accepted")
	}
	bad = append([]byte{}, b...)
	binary.LittleEndian.PutUint32(bad[28:], 1)
	if _, e := playerMediaAudioDuration(bad, "audio/wav"); e == nil {
		t.Fatal("forged byte rate accepted")
	}
}
func TestPlayerMediaEncodedMP3FrameDuration(t *testing.T) {
	b := make([]byte, 834)
	copy(b, []byte{0xff, 0xfb, 0x90, 0})
	copy(b[417:], []byte{0xff, 0xfb, 0x90, 0})
	if ms, e := playerMediaAudioDuration(b, "audio/mpeg"); e != nil || ms != 53 {
		t.Fatalf("encoded frame duration: %d %v", ms, e)
	}
	if _, e := playerMediaAudioDuration(b[:len(b)-1], "audio/mpeg"); e == nil {
		t.Fatal("incomplete final frame accepted")
	}
}
func TestPlayerMediaSendPermitCannotBeReconstructedOrReused(t *testing.T) {
	p := &PlayerMediaSendPermit{owner: &PlayerMediaExecutionService{}}
	var successes atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, e := p.Consume(); e == nil {
				successes.Add(1)
			}
		}()
	}
	wg.Wait()
	if successes.Load() != 1 {
		t.Fatalf("send permits: %d", successes.Load())
	}
	if _, e := (&PlayerMediaSendPermit{}).Consume(); e == nil {
		t.Fatal("ownerless permit admitted")
	}
}
