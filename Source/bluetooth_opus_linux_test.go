//go:build linux && bluetooth

package main

import (
	"math"
	"testing"
)

// TestBluetoothOpusEncoderFrames validates the Linux libopus path: one 10 ms /
// 480-sample stereo frame at 160 kb/s CBR must be exactly 200 bytes and carry
// the CELT fullband stereo TOC byte 0xF4 used by the 0x36 speaker sub-packet.
// Skipped when libopus.so.0 is not installed.
func TestBluetoothOpusEncoderFrames(t *testing.T) {
	enc, backend, err := newBluetoothOpusStreamEncoder("")
	if err != nil {
		t.Skipf("libopus not available: %v", err)
	}
	defer enc.Close()
	if backend != "libopus" {
		t.Fatalf("backend=%q want libopus", backend)
	}
	tick := make([]float32, btSpeakerSourceTickMono)
	for i := range tick {
		tick[i] = float32(0.5 * math.Sin(2*math.Pi*440*float64(i)/btOpusSampleRate))
	}
	packet, err := enc.EncodeSourceTick(tick)
	if err != nil {
		t.Fatalf("EncodeSourceTick: %v", err)
	}
	if len(packet) != btOpusPacketSize {
		t.Fatalf("packet size=%d want %d", len(packet), btOpusPacketSize)
	}
	if packet[0] != 0xF4 {
		t.Fatalf("Opus TOC byte=0x%02X want 0xF4 (CELT fullband 10 ms stereo)", packet[0])
	}
	// Silence tick must also produce a valid packet.
	silent, err := enc.EncodeSourceTick(make([]float32, btSpeakerSourceTickMono))
	if err != nil {
		t.Fatalf("EncodeSourceTick(silence): %v", err)
	}
	if len(silent) != btOpusPacketSize {
		t.Fatalf("silent packet size=%d want %d", len(silent), btOpusPacketSize)
	}
}
