//go:build linux && usb

package main

import (
	"encoding/binary"
	"testing"
)

// TestAlsaSharedPCMMixing verifies the Linux channel map used by the ALSA
// engine: haptics are written to channels 2 (left) and 3 (right) as S16_LE,
// while the speaker channels stay untouched by the shared haptic queue.
func TestAlsaSharedPCMMixing(t *testing.T) {
	h := &hapticAudioEngine{
		channels:     alsaChannels,
		sampleRate:   alsaSampleRate,
		bits:         alsaBits,
		blockAlign:   alsaBlockAlign,
		floatPCM:     false,
		leftChannel:  alsaHapticLeft,
		rightChannel: alsaHapticRight,
	}
	h.EnableSharedPCM()
	frames := alsaBlockFrames
	samples := make([]int8, frames*2)
	for i := 0; i < frames; i++ {
		samples[i*2] = 100
		samples[i*2+1] = -100
	}
	h.PushSharedSamples(samples, canonicalHapticSampleRate)
	block := make([]byte, frames*alsaBlockAlign)
	if !h.mixSharedPCM(block, frames) {
		t.Fatal("mixSharedPCM reported silence for non-zero input")
	}
	for _, frame := range []int{0, frames / 2, frames - 1} {
		off := frame * alsaBlockAlign
		left := int16(binary.LittleEndian.Uint16(block[off+alsaHapticLeft*2 : off+alsaHapticLeft*2+2]))
		right := int16(binary.LittleEndian.Uint16(block[off+alsaHapticRight*2 : off+alsaHapticRight*2+2]))
		if left <= 20000 || right >= -20000 {
			t.Fatalf("frame %d: haptic channels wrong: left=%d right=%d", frame, left, right)
		}
		for _, ch := range []int{0, 1} {
			if v := int16(binary.LittleEndian.Uint16(block[off+ch*2 : off+ch*2+2])); v != 0 {
				t.Fatalf("frame %d: speaker channel %d was modified: %d", frame, ch, v)
			}
		}
	}
}

// TestAlsaNullDevice writes one block through the real ALSA library to the
// kernel "null" PCM. It is skipped when libasound is not installed.
func TestAlsaNullDevice(t *testing.T) {
	if err := alsaLoadLibrary(); err != nil {
		t.Skipf("libasound not available: %v", err)
	}
	pcm, err := alsaOpenPCM("null")
	if err != nil {
		t.Skipf("ALSA null device unavailable: %v", err)
	}
	defer alsaClosePCM(pcm)
	if err := alsaConfigurePCM(pcm); err != nil {
		t.Fatalf("configure null PCM: %v", err)
	}
	h := &hapticAudioEngine{blockAlign: alsaBlockAlign, channels: alsaChannels, sampleRate: alsaSampleRate}
	block := make([]byte, alsaBlockFrames*alsaBlockAlign)
	// Put a tone on both haptic channels.
	for f := 0; f < alsaBlockFrames; f++ {
		v := int16(8000)
		if f%2 == 1 {
			v = -8000
		}
		off := f * alsaBlockAlign
		binary.LittleEndian.PutUint16(block[off+alsaHapticLeft*2:], uint16(v))
		binary.LittleEndian.PutUint16(block[off+alsaHapticRight*2:], uint16(v))
	}
	for i := 0; i < 4; i++ {
		h.alsaWriteBlock(pcm, block, alsaBlockFrames)
	}
	h.mu.Lock()
	errs := h.writeErrors
	h.mu.Unlock()
	if errs != 0 {
		t.Fatalf("alsaWriteBlock reported %d write errors on null device", errs)
	}
}
