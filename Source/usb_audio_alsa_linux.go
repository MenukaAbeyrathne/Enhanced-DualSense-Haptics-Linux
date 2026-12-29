//go:build linux && usb

package main

// Linux USB haptics audio engine.
//
// Replaces the Windows GameInput/WASAPI engine (usb_audio_shared_windows.go).
// The DualSense USB audio class interface exposes one 4-channel 48 kHz PCM:
//   channel 0 (FL): unused
//   channel 1 (FR): internal speaker
//   channel 2 (RL): left haptic actuator
//   channel 3 (RR): right haptic actuator
//
// The Bridge opens the raw ALSA hardware device (hw:CARD=..) and streams
// interleaved S16_LE 4-channel PCM, exactly like the canonical 48 kHz Common
// Feel reference path on Windows. libasound is loaded at runtime with dlopen so
// no ALSA development headers are required to build.

/*
#cgo LDFLAGS: -ldl
#include <dlfcn.h>
#include <stdio.h>
#include <stdlib.h>
#include <stdint.h>

typedef int (*alsa_open_fn)(void **, const char *, int, int);
typedef int (*alsa_set_params_fn)(void *, int, int, unsigned int, unsigned int, int, unsigned int);
typedef long (*alsa_writei_fn)(void *, const void *, unsigned long);
typedef int (*alsa_recover_fn)(void *, int, int);
typedef int (*alsa_close_fn)(void *);
typedef const char *(*alsa_strerror_fn)(int);

static void *alsa_lib;
static alsa_open_fn alsa_p_open;
static alsa_set_params_fn alsa_p_set_params;
static alsa_writei_fn alsa_p_writei;
static alsa_recover_fn alsa_p_recover;
static alsa_close_fn alsa_p_close;
static alsa_strerror_fn alsa_p_strerror;

static int alsa_load(char *errbuf, int errlen) {
	if (alsa_lib) {
		return 0;
	}
	alsa_lib = dlopen("libasound.so.2", RTLD_NOW | RTLD_LOCAL);
	if (!alsa_lib) {
		alsa_lib = dlopen("libasound.so", RTLD_NOW | RTLD_LOCAL);
	}
	if (!alsa_lib) {
		const char *e = dlerror();
		snprintf(errbuf, errlen, "%s", e ? e : "libasound.so.2 not found");
		return -1;
	}
	alsa_p_open = (alsa_open_fn)dlsym(alsa_lib, "snd_pcm_open");
	alsa_p_set_params = (alsa_set_params_fn)dlsym(alsa_lib, "snd_pcm_set_params");
	alsa_p_writei = (alsa_writei_fn)dlsym(alsa_lib, "snd_pcm_writei");
	alsa_p_recover = (alsa_recover_fn)dlsym(alsa_lib, "snd_pcm_recover");
	alsa_p_close = (alsa_close_fn)dlsym(alsa_lib, "snd_pcm_close");
	alsa_p_strerror = (alsa_strerror_fn)dlsym(alsa_lib, "snd_strerror");
	if (!alsa_p_open || !alsa_p_set_params || !alsa_p_writei || !alsa_p_recover || !alsa_p_close) {
		snprintf(errbuf, errlen, "libasound is missing required PCM symbols");
		return -2;
	}
	return 0;
}

static void *alsa_pcm_open(const char *name, int *out_err) {
	void *pcm = NULL;
	if (!alsa_p_open) {
		if (out_err) *out_err = -1;
		return NULL;
	}
	// SND_PCM_STREAM_PLAYBACK = 0, mode = 0 (blocking).
	int rc = alsa_p_open(&pcm, name, 0, 0);
	if (out_err) *out_err = rc;
	if (rc < 0) return NULL;
	return pcm;
}

static int alsa_pcm_set_params_4ch(void *pcm, unsigned int rate, unsigned int latency_us) {
	// SND_PCM_FORMAT_S16_LE = 2, SND_PCM_ACCESS_RW_INTERLEAVED = 3.
	// soft_resample = 1 lets ALSA adapt if a card rejects exactly 48 kHz.
	return alsa_p_set_params(pcm, 2, 3, 4, rate, 1, latency_us);
}

static long alsa_pcm_writei_frames(void *pcm, const void *buf, unsigned long frames) {
	return alsa_p_writei(pcm, buf, frames);
}

static int alsa_pcm_recover_err(void *pcm, int err, int silent) {
	return alsa_p_recover(pcm, err, silent);
}

static int alsa_pcm_close_handle(void *pcm) {
	if (!pcm || !alsa_p_close) return 0;
	return alsa_p_close(pcm);
}

static const char *alsa_pcm_error_text(int err) {
	if (alsa_p_strerror) return alsa_p_strerror(err);
	return "unknown ALSA error";
}
*/
import "C"

import (
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"
)

const (
	alsaSampleRate       = canonicalHapticSampleRate
	alsaChannels         = 4
	alsaBits             = 16
	alsaBlockAlign       = alsaChannels * (alsaBits / 8)
	alsaHapticLeft       = 2
	alsaHapticRight      = 3
	alsaBlockFrames      = 512 // ~10.67 ms, matches the 0x36 haptic cadence
	alsaRequestedLatency = 22000
)

type hapticAudioEngine struct {
	mu                sync.Mutex
	enumerator        uintptr // kept for API parity with the Windows engine; unused
	endpointID        string
	deviceName        string
	formatName        string
	channels          int
	sampleRate        int
	bits              int
	blockAlign        int
	floatPCM          bool
	leftChannel       int
	rightChannel      int
	bufferFrames      uint32
	requestedBufferMS float64
	defaultPeriodMS   float64
	primeFrames       uint32
	closed            bool
	lastError         string

	sharedMode   bool
	sharedPCM    sharedPCMQueue
	scratchLeft  []float64
	scratchRight []float64
	speaker      *controllerSpeakerEngine

	pcm              unsafe.Pointer // snd_pcm_t*
	renderTicks      uint64
	writeErrors      uint64
	underruns        uint64
	releasedFrames   uint64
	nonSilentBuffers uint64
	silentBuffers    uint64
	stop             chan struct{}
	done             chan struct{}
}

type alsaCard struct {
	index   int
	id      string
	name    string
	isSense bool
}

func alsaLoadLibrary() error {
	errBuf := (*C.char)(C.calloc(1, 256))
	if errBuf == nil {
		return errors.New("out of memory")
	}
	defer C.free(unsafe.Pointer(errBuf))
	rc := C.alsa_load(errBuf, C.int(256))
	if rc != 0 {
		return errors.New(C.GoString(errBuf))
	}
	return nil
}

func alsaErrText(code C.int) string {
	return C.GoString(C.alsa_pcm_error_text(code))
}

// alsaListCards parses /proc/asound/cards and identifies the DualSense card
// through sysfs USB IDs, with a name fallback.
func alsaListCards() []alsaCard {
	data, err := os.ReadFile("/proc/asound/cards")
	if err != nil {
		return nil
	}
	var cards []alsaCard
	for _, line := range strings.Split(string(data), "\n") {
		// Example: " 1 [DualSense      ]: USB-Audio - DualSense Wireless Controller"
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "---") {
			continue
		}
		open := strings.Index(trimmed, "[")
		closeIdx := strings.Index(trimmed, "]")
		colon := strings.Index(trimmed, ":")
		if open < 0 || closeIdx < 0 || closeIdx < open || colon < 0 {
			continue
		}
		index, err := strconv.Atoi(strings.TrimSpace(trimmed[:open]))
		if err != nil {
			continue
		}
		id := strings.TrimSpace(trimmed[open+1 : closeIdx])
		desc := strings.TrimSpace(trimmed[colon+1:])
		desc = strings.TrimPrefix(desc, "USB-Audio - ")
		card := alsaCard{index: index, id: id, name: desc}
		card.isSense = alsaCardIsDualSense(card)
		cards = append(cards, card)
	}
	return cards
}

func alsaCardIsDualSense(card alsaCard) bool {
	low := strings.ToLower(card.id + " " + card.name)
	if strings.Contains(low, "dualsense") || strings.Contains(low, "wireless controller") || strings.Contains(low, "ps5") {
		return true
	}
	if vid, pid, ok := alsaCardUSBBytes(card.index); ok {
		return vid == sonyVID && (pid == dualSensePID || pid == dualSenseEdgePID)
	}
	return false
}

// alsaCardUSBBytes walks from /sys/class/sound/cardN/device to the parent USB
// device and reads idVendor/idProduct.
func alsaCardUSBBytes(index int) (int, int, bool) {
	base, err := filepath.EvalSymlinks(filepath.Join("/sys/class/sound", fmt.Sprintf("card%d", index), "device"))
	if err != nil {
		return 0, 0, false
	}
	dir := base
	for i := 0; i < 4; i++ {
		vidBytes, e1 := os.ReadFile(filepath.Join(dir, "idVendor"))
		pidBytes, e2 := os.ReadFile(filepath.Join(dir, "idProduct"))
		if e1 == nil && e2 == nil {
			vid, err1 := strconv.ParseInt(strings.TrimSpace(string(vidBytes)), 16, 32)
			pid, err2 := strconv.ParseInt(strings.TrimSpace(string(pidBytes)), 16, 32)
			if err1 == nil && err2 == nil {
				return int(vid), int(pid), true
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return 0, 0, false
}

func alsaOpenPCM(device string) (unsafe.Pointer, error) {
	cs := C.CString(device)
	defer C.free(unsafe.Pointer(cs))
	var errCode C.int
	pcm := C.alsa_pcm_open(cs, &errCode)
	if pcm == nil {
		return nil, fmt.Errorf("snd_pcm_open(%q): %s (%d)", device, alsaErrText(errCode), int(errCode))
	}
	return pcm, nil
}

func alsaConfigurePCM(pcm unsafe.Pointer) error {
	rc := C.alsa_pcm_set_params_4ch(pcm, C.uint(alsaSampleRate), C.uint(alsaRequestedLatency))
	if rc < 0 {
		return fmt.Errorf("snd_pcm_set_params(4ch, 48000Hz, S16_LE): %s (%d)", alsaErrText(rc), int(rc))
	}
	return nil
}

func alsaClosePCM(pcm unsafe.Pointer) {
	if pcm != nil {
		_ = C.alsa_pcm_close_handle(pcm)
	}
}

// openHapticAudioEngine opens the first DualSense USB audio card. The optional
// DUALSENSE_ALSA_DEVICE environment variable forces an explicit ALSA device
// name (for example "hw:2,0" or "null") for troubleshooting and tests.
func openHapticAudioEngine(preferredID int) (*hapticAudioEngine, []string, error) {
	details := []string{}
	if err := alsaLoadLibrary(); err != nil {
		return nil, append(details, "libasound load: "+err.Error()), fmt.Errorf("ALSA unavailable: %w", err)
	}
	if override := strings.TrimSpace(os.Getenv("DUALSENSE_ALSA_DEVICE")); override != "" {
		pcm, err := alsaOpenPCM(override)
		if err != nil {
			return nil, append(details, "ALSA override open failed: "+err.Error()), err
		}
		if err := alsaConfigurePCM(pcm); err != nil {
			alsaClosePCM(pcm)
			return nil, append(details, "ALSA override configure failed: "+err.Error()), err
		}
		h := newAlsaHapticEngine(override, "override")
		h.pcm = pcm
		details = append(details, fmt.Sprintf("OPEN ALSA override %s | %s | L=%d R=%d", h.deviceName, h.formatName, h.leftChannel, h.rightChannel))
		go h.renderLoop()
		return h, details, nil
	}
	cards := alsaListCards()
	var candidates []alsaCard
	for _, c := range cards {
		details = append(details, fmt.Sprintf("ALSA [%d] %s | id=%s | dualsense=%t", c.index, c.name, c.id, c.isSense))
		if c.isSense {
			candidates = append(candidates, c)
		}
	}
	if preferredID >= 0 {
		for i, c := range candidates {
			if c.index == preferredID {
				candidates = append([]alsaCard{c}, append(candidates[:i], candidates[i+1:]...)...)
				details = append(details, fmt.Sprintf("ALSA manual priority: index %d", preferredID))
				break
			}
		}
	}

	var lastErr error
	for _, c := range candidates {
		device := fmt.Sprintf("hw:CARD=%s,DEV=0", c.id)
		var pcm unsafe.Pointer
		var openErr error
		// PipeWire/WirePlumber can briefly hold the card right after a profile
		// change or reconnect. Retry for a short window before giving up.
		for attempt := 0; attempt < 12; attempt++ {
			pcm, openErr = alsaOpenPCM(device)
			if pcm != nil {
				break
			}
			if attempt == 0 {
				pcm, openErr = alsaOpenPCM(fmt.Sprintf("hw:%d,0", c.index))
				if pcm != nil {
					break
				}
			}
			time.Sleep(150 * time.Millisecond)
		}
		if pcm == nil {
			lastErr = openErr
			details = append(details, fmt.Sprintf("ALSA open %s failed: %v", device, openErr))
			continue
		}
		if err := alsaConfigurePCM(pcm); err != nil {
			_ = C.alsa_pcm_close_handle(pcm)
			lastErr = err
			details = append(details, fmt.Sprintf("ALSA configure %s failed: %v", device, err))
			continue
		}
		h := newAlsaHapticEngine(c.name, c.id)
		h.pcm = pcm
		details = append(details, fmt.Sprintf("OPEN ALSA %s | %s | L=%d R=%d", h.deviceName, h.formatName, h.leftChannel, h.rightChannel))
		go h.renderLoop()
		return h, details, nil
	}
	if lastErr == nil {
		lastErr = errors.New("no DualSense USB audio card found")
	}
	return nil, append(details, "ALSA result: "+lastErr.Error()), fmt.Errorf("no DualSense ALSA haptic device could be opened: %w", lastErr)
}

func newAlsaHapticEngine(deviceName, endpointID string) *hapticAudioEngine {
	return &hapticAudioEngine{
		enumerator:        0,
		endpointID:        endpointID,
		deviceName:        deviceName,
		formatName:        fmt.Sprintf("ALSA %s S16_LE 4ch 48000Hz block=%d", deviceName, alsaBlockAlign),
		channels:          alsaChannels,
		sampleRate:        alsaSampleRate,
		bits:              alsaBits,
		blockAlign:        alsaBlockAlign,
		floatPCM:          false,
		leftChannel:       alsaHapticLeft,
		rightChannel:      alsaHapticRight,
		bufferFrames:      alsaBlockFrames * 2,
		requestedBufferMS: float64(alsaRequestedLatency) / 1000.0,
		defaultPeriodMS:   float64(alsaBlockFrames) * 1000.0 / float64(alsaSampleRate),
		primeFrames:       alsaBlockFrames,
		stop:              make(chan struct{}),
		done:              make(chan struct{}),
	}
}

func audioDeviceDiagnostics() []string {
	lines := []string{"ALSA: scanning /proc/asound/cards for a DualSense USB audio card"}
	if err := alsaLoadLibrary(); err != nil {
		lines = append(lines, "ALSA library: "+err.Error())
	}
	cards := alsaListCards()
	if len(cards) == 0 {
		lines = append(lines, "ALSA: no sound cards found")
	}
	for _, c := range cards {
		lines = append(lines, fmt.Sprintf("ALSA [%d] %s | id=%s | dualsense=%t", c.index, c.name, c.id, c.isSense))
	}
	lines = append(lines, "ALSA hint: haptics need the 4-channel output (channels 2/3). In KDE Sound settings set the DualSense Profile to Pro Audio if channels 2/3 stay silent.")
	return lines
}

// defaultUSBPlaybackRoles reports when PipeWire's default output sink is the
// DualSense. Like the Windows version it never changes the user's default.
func defaultUSBPlaybackRoles(_ uintptr, _ string) []string {
	out, err := exec.Command("pactl", "get-default-sink").Output()
	if err != nil {
		return nil
	}
	sink := strings.ToLower(strings.TrimSpace(string(out)))
	if sink == "" {
		return nil
	}
	if strings.Contains(sink, "dualsense") || strings.Contains(sink, "wireless_controller") ||
		strings.Contains(sink, "wireless-controller") || strings.Contains(sink, "ps5") {
		return []string{"PipeWire default output"}
	}
	return nil
}

// configureDualSenseProAudioProfile switches the PipeWire card profile to
// pro-audio (best effort) so the 4-channel haptic outputs are routed. This
// mirrors the documented manual step ("Profile: Pro Audio") and is skipped
// silently when pactl or PipeWire is not available.
func configureDualSenseProAudioProfile() {
	out, err := exec.Command("pactl", "list", "short", "cards").Output()
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Split(line, "\t")
		if len(fields) < 2 {
			continue
		}
		name := strings.TrimSpace(fields[1])
		low := strings.ToLower(name)
		if !strings.Contains(low, "dualsense") && !strings.Contains(low, "wireless_controller") &&
			!strings.Contains(low, "wireless-controller") && !strings.Contains(low, "ps5") {
			continue
		}
		cmd := exec.Command("pactl", "set-card-profile", name, "pro-audio")
		if err := cmd.Run(); err != nil {
			if runtimeDiagnosticsEnabled() {
				fmt.Printf("ALSA: could not set PipeWire card profile pro-audio for %s: %v\n", name, err)
			}
			return
		}
		if runtimeDiagnosticsEnabled() {
			fmt.Printf("ALSA: PipeWire card %s profile set to pro-audio.\n", name)
		}
		time.Sleep(250 * time.Millisecond)
		return
	}
}

func clampAudioSample(v float64) float64 {
	return math.Max(-0.99, math.Min(0.99, v))
}

func (h *hapticAudioEngine) EnableSharedPCM() {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.sharedMode = true
	h.sharedPCM.reset()
	h.mu.Unlock()
}

func (h *hapticAudioEngine) PushSharedSamples(samples []int8, sourceRate int) {
	if h == nil || len(samples) < 2 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	h.sharedMode = true
	h.sharedPCM.pushAtRate(samples, sourceRate)
}

func (h *hapticAudioEngine) mixSharedPCM(dst []byte, frames int) bool {
	if h == nil || !h.sharedMode || frames <= 0 {
		return false
	}
	if cap(h.scratchLeft) < frames {
		h.scratchLeft = make([]float64, frames)
		h.scratchRight = make([]float64, frames)
	}
	left := h.scratchLeft[:frames]
	right := h.scratchRight[:frames]
	rendered := h.sharedPCM.renderInto(left, right, h.sampleRate)
	wrote := false
	for frame := 0; frame < rendered; frame++ {
		lv, rv := clampAudioSample(left[frame]), clampAudioSample(right[frame])
		if math.Abs(lv) > 0.000001 || math.Abs(rv) > 0.000001 {
			wrote = true
		}
		if h.floatPCM {
			lo, ro := frame*h.blockAlign+h.leftChannel*4, frame*h.blockAlign+h.rightChannel*4
			if lo+4 <= len(dst) {
				*(*uint32)(unsafe.Pointer(&dst[lo])) = math.Float32bits(float32(lv))
			}
			if ro+4 <= len(dst) {
				*(*uint32)(unsafe.Pointer(&dst[ro])) = math.Float32bits(float32(rv))
			}
		} else {
			l, r := int16(lv*32767), int16(rv*32767)
			lo, ro := frame*h.blockAlign+h.leftChannel*2, frame*h.blockAlign+h.rightChannel*2
			if lo+2 <= len(dst) {
				dst[lo], dst[lo+1] = byte(l), byte(uint16(l)>>8)
			}
			if ro+2 <= len(dst) {
				dst[ro], dst[ro+1] = byte(r), byte(uint16(r)>>8)
			}
		}
	}
	return wrote
}

// alsaWriteBlock writes one interleaved block, retrying short writes and
// recovering from underruns (EPIPE) like a normal low-latency ALSA client.
func (h *hapticAudioEngine) alsaWriteBlock(pcm unsafe.Pointer, block []byte, frames int) {
	written := 0
	for written < frames {
		off := written * h.blockAlign
		rc := C.alsa_pcm_writei_frames(pcm, unsafe.Pointer(&block[off]), C.ulong(frames-written))
		if rc < 0 {
			h.mu.Lock()
			h.writeErrors++
			h.lastError = fmt.Sprintf("snd_pcm_writei: %s (%d)", alsaErrText(C.int(rc)), int(rc))
			underrun := rc == -32
			if underrun {
				h.underruns++
			}
			h.mu.Unlock()
			if rec := C.alsa_pcm_recover_err(pcm, C.int(rc), 1); rec < 0 {
				time.Sleep(5 * time.Millisecond)
			}
			if underrun {
				// Buffer was reset; restart the block from the beginning.
				written = 0
			}
			continue
		}
		written += int(rc)
	}
}

func (h *hapticAudioEngine) renderLoop() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(h.done)

	block := make([]byte, alsaBlockFrames*h.blockAlign)
	for {
		select {
		case <-h.stop:
			return
		default:
		}
		clear(block)
		h.mu.Lock()
		if h.closed {
			h.mu.Unlock()
			return
		}
		h.renderTicks++
		silent := true
		if h.sharedMode && h.mixSharedPCM(block, alsaBlockFrames) {
			silent = false
		}
		if h.speaker != nil && h.speaker.renderUSB(block, alsaBlockFrames, h.channels, h.blockAlign, h.floatPCM) {
			silent = false
		}
		pcm := h.pcm
		if silent {
			h.silentBuffers++
		} else {
			h.nonSilentBuffers++
		}
		h.releasedFrames += uint64(alsaBlockFrames)
		h.mu.Unlock()
		if pcm == nil {
			return
		}
		h.alsaWriteBlock(pcm, block, alsaBlockFrames)
	}
}

func (h *hapticAudioEngine) Close() {
	if h == nil {
		return
	}
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	h.closed = true
	close(h.stop)
	h.mu.Unlock()
	<-h.done
	pcm := h.pcm
	h.pcm = nil
	alsaClosePCM(pcm)
}
