//go:build linux && bluetooth

package main

// Linux Bluetooth controller-speaker Opus encoder.
//
// Replaces the Windows FFmpeg DLL loader (bluetooth_opus_ffmpeg_windows.go).
// The packet format is identical: Opus 48 kHz stereo CBR 160 kb/s, 10 ms
// frames, exactly 200 bytes per 0x36 packet. libopus is loaded at runtime with
// dlopen so the build needs no libopus development headers; the runtime package
// is "opus" (libopus.so.0) on Fedora/Nobara.

/*
#cgo LDFLAGS: -ldl
#include <dlfcn.h>
#include <stdio.h>
#include <stdlib.h>
#include <stdint.h>

typedef void *(*opus_create_fn)(int32_t Fs, int channels, int application, int *error);
typedef int (*opus_encode_float_fn)(void *st, const float *pcm, int frame_size, unsigned char *data, int32_t max_data_bytes);
typedef int (*opus_ctl_fn)(void *st, int request, ...);
typedef void (*opus_destroy_fn)(void *st);

static void *opus_lib;
static opus_create_fn opus_p_create;
static opus_encode_float_fn opus_p_encode_float;
static opus_ctl_fn opus_p_ctl;
static opus_destroy_fn opus_p_destroy;

static int opus_load(char *errbuf, int errlen) {
	if (opus_lib) return 0;
	opus_lib = dlopen("libopus.so.0", RTLD_NOW | RTLD_LOCAL);
	if (!opus_lib) opus_lib = dlopen("libopus.so", RTLD_NOW | RTLD_LOCAL);
	if (!opus_lib) {
		const char *e = dlerror();
		snprintf(errbuf, errlen, "%s", e ? e : "libopus.so.0 not found (install the opus package)");
		return -1;
	}
	opus_p_create = (opus_create_fn)dlsym(opus_lib, "opus_encoder_create");
	opus_p_encode_float = (opus_encode_float_fn)dlsym(opus_lib, "opus_encode_float");
	opus_p_ctl = (opus_ctl_fn)dlsym(opus_lib, "opus_encoder_ctl");
	opus_p_destroy = (opus_destroy_fn)dlsym(opus_lib, "opus_encoder_destroy");
	if (!opus_p_create || !opus_p_encode_float || !opus_p_ctl || !opus_p_destroy) {
		snprintf(errbuf, errlen, "libopus is missing required encoder symbols");
		return -2;
	}
	return 0;
}

static void *opus_encoder_new(int fs, int channels, int application, int *err) {
	if (!opus_p_create) { if (err) *err = -1; return NULL; }
	return opus_p_create(fs, channels, application, err);
}

static int opus_encoder_set_int(void *st, int request, int value) {
	return opus_p_ctl(st, request, value);
}

static int opus_encoder_encode_float(void *st, const float *pcm, int frame_size, unsigned char *data, int max_bytes) {
	return opus_p_encode_float(st, pcm, frame_size, data, max_bytes);
}

static void opus_encoder_free(void *st) {
	if (st && opus_p_destroy) opus_p_destroy(st);
}
*/
import "C"

import (
	"fmt"
	"math"
	"sync"
	"unsafe"
)

const (
	btOpusSampleRate        = 48000
	btOpusChannels          = 2
	btOpusFrameMono         = 480
	btSpeakerSourceTickMono = 512
	btOpusPacketSize        = 200

	opusApplicationAudio = 2049
	opusSetBitrateReq    = 4002
	opusSetVBRReq        = 4006
	opusSetComplexityReq = 4010
)

type bluetoothOpusStreamEncoder struct {
	mu     sync.Mutex
	enc    unsafe.Pointer
	stereo []float32
	packet []byte
	closed bool
}

func opusLoadLibrary() error {
	errBuf := (*C.char)(C.calloc(1, 256))
	if errBuf == nil {
		return fmt.Errorf("out of memory")
	}
	defer C.free(unsafe.Pointer(errBuf))
	if rc := C.opus_load(errBuf, C.int(256)); rc != 0 {
		return fmt.Errorf("%s", C.GoString(errBuf))
	}
	return nil
}

func newBluetoothOpusStreamEncoder(_ string) (*bluetoothOpusStreamEncoder, string, error) {
	if err := opusLoadLibrary(); err != nil {
		return nil, "libopus", err
	}
	var opusErr C.int
	enc := C.opus_encoder_new(C.int(btOpusSampleRate), C.int(btOpusChannels), C.int(opusApplicationAudio), &opusErr)
	if enc == nil || opusErr != 0 {
		return nil, "libopus", fmt.Errorf("opus_encoder_create failed: %d", int(opusErr))
	}
	if rc := C.opus_encoder_set_int(enc, opusSetBitrateReq, 160000); rc < 0 {
		C.opus_encoder_free(enc)
		return nil, "libopus", fmt.Errorf("OPUS_SET_BITRATE(160000) failed: %d", int(rc))
	}
	if rc := C.opus_encoder_set_int(enc, opusSetVBRReq, 0); rc < 0 {
		C.opus_encoder_free(enc)
		return nil, "libopus", fmt.Errorf("OPUS_SET_VBR(off) failed: %d", int(rc))
	}
	if rc := C.opus_encoder_set_int(enc, opusSetComplexityReq, 5); rc < 0 {
		C.opus_encoder_free(enc)
		return nil, "libopus", fmt.Errorf("OPUS_SET_COMPLEXITY(5) failed: %d", int(rc))
	}
	return &bluetoothOpusStreamEncoder{
		enc:    enc,
		stereo: make([]float32, btOpusFrameMono*btOpusChannels),
		packet: make([]byte, btOpusPacketSize),
	}, "libopus", nil
}

func (e *bluetoothOpusStreamEncoder) Close() {
	if e == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.enc != nil {
		C.opus_encoder_free(e.enc)
		e.enc = nil
	}
	e.closed = true
}

// EncodeSourceTick encodes exactly one Bluetooth speaker clock tick. The 0x36
// writer advances every ~10.667 ms (512 source samples at 48 kHz), while the
// controller expects one 10 ms / 480-sample Opus packet in each report. The
// 512 -> 480 resampling and stereo duplication are identical to the original.
func (e *bluetoothOpusStreamEncoder) EncodeSourceTick(source []float32) ([]byte, error) {
	if e == nil {
		return nil, fmt.Errorf("Bluetooth Opus stream encoder is closed")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.enc == nil || e.closed {
		return nil, fmt.Errorf("Bluetooth Opus stream encoder is closed")
	}
	for i := range e.stereo {
		e.stereo[i] = 0
	}
	n := minInt(len(source), btSpeakerSourceTickMono)
	if n > 0 {
		for i := 0; i < btOpusFrameMono; i++ {
			pos := float64(i) * float64(btSpeakerSourceTickMono-1) / float64(btOpusFrameMono-1)
			lo := int(pos)
			hi := lo + 1
			if hi >= btSpeakerSourceTickMono {
				hi = btSpeakerSourceTickMono - 1
			}
			var a, b float32
			if lo < n {
				a = source[lo]
			}
			if hi < n {
				b = source[hi]
			}
			frac := float32(pos - float64(lo))
			v := a*(1-frac) + b*frac
			if float32(math.Abs(float64(v))) > .99 {
				if v > 0 {
					v = .99
				} else {
					v = -.99
				}
			}
			e.stereo[i*2], e.stereo[i*2+1] = v, v
		}
	}

	rc := C.opus_encoder_encode_float(
		e.enc,
		(*C.float)(unsafe.Pointer(&e.stereo[0])),
		C.int(btOpusFrameMono),
		(*C.uchar)(unsafe.Pointer(&e.packet[0])),
		C.int(btOpusPacketSize),
	)
	if rc < 0 {
		return nil, fmt.Errorf("opus_encode_float=%d", int(rc))
	}
	if int(rc) != btOpusPacketSize {
		return nil, fmt.Errorf("unexpected Opus packet size=%d want=%d toc=0x%02X", int(rc), btOpusPacketSize, e.packet[0])
	}
	out := make([]byte, btOpusPacketSize)
	copy(out, e.packet)
	return out, nil
}

// Kept as a diagnostic/test helper with the same contract as the Windows build.
func encodeBluetoothOpusCollisionPCM(pcm []float32, beamngPath string) ([][]byte, string, error) {
	if len(pcm) == 0 {
		return nil, "", fmt.Errorf("empty PCM")
	}
	enc, backend, err := newBluetoothOpusStreamEncoder(beamngPath)
	if err != nil {
		return nil, backend, err
	}
	defer enc.Close()
	frames := make([][]byte, 0, (len(pcm)+btSpeakerSourceTickMono-1)/btSpeakerSourceTickMono)
	for start := 0; start < len(pcm); start += btSpeakerSourceTickMono {
		tick := make([]float32, btSpeakerSourceTickMono)
		copy(tick, pcm[start:minInt(start+btSpeakerSourceTickMono, len(pcm))])
		packet, err := enc.EncodeSourceTick(tick)
		if err != nil {
			return nil, backend, err
		}
		frames = append(frames, packet)
	}
	return frames, backend, nil
}
