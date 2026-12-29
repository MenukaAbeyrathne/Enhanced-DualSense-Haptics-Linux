//go:build linux

package main

import (
	"os"
	"path/filepath"
	"strings"
)

// platformConfigDir returns the writable per-user configuration directory on
// Linux. This is required for AppImage/read-only installs where the folder next
// to the executable cannot be written.
func platformConfigDir() string {
	if v := strings.TrimSpace(os.Getenv("EDS_CONFIG_DIR")); v != "" {
		return v
	}
	if v := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); v != "" {
		return filepath.Join(v, "enhanced-dualsense")
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".config", "enhanced-dualsense")
	}
	return ""
}
