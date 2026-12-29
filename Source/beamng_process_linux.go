//go:build linux && (usb || bluetooth)

package main

// Linux replacement for beamng_process_windows.go.
//
// Process presence is read from /proc without opening or modifying any other
// process. Foreground-window detection is not available in a portable way on
// Linux (especially KDE Plasma / Wayland), so this sampler reports a running
// BeamNG process as foreground while it is alive. The BeamNG mod's own DMB2
// focus packets remain the primary focus signal, and mic_mute_led.go already
// turns the LED off when Lua reports focus loss. A dead BeamNG process still
// releases the LED.

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

func readTrimFile(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func beamNGGameProcessStatusLinux() (present, foreground, valid bool) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return false, false, false
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pid := entry.Name()
		if pid == "" || pid[0] < '0' || pid[0] > '9' {
			continue
		}
		comm := strings.ToLower(readTrimFile(filepath.Join("/proc", pid, "comm")))
		cmdline := strings.ToLower(strings.ReplaceAll(readTrimFile(filepath.Join("/proc", pid, "cmdline")), "\x00", " "))
		if strings.Contains(comm, "beamng") || strings.Contains(cmdline, "beamng.drive") {
			present = true
			break
		}
	}
	if !present {
		return false, false, true
	}
	// Without a portable foreground-window API, a running BeamNG is treated as
	// foreground. Explicit focus loss comes from the mod (DMB2) instead.
	return true, true, true
}

func startMicMuteGameProcessMonitor(done <-chan struct{}) {
	go func() {
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				alive, focused, valid := beamNGGameProcessStatusLinux()
				if valid {
					noteBeamNGProcessFocusSample(alive, focused, time.Now())
				}
			}
		}
	}()
}
