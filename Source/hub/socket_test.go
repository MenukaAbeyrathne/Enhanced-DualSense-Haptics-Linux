//go:build linux

package main

import (
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestBridgeSocketPathMatchesHubDirectory(t *testing.T) {
	got := bridgeSocketPath("/run/user/1000/enhanced-dualsense/control.sock")
	want := "/run/user/1000/enhanced-dualsense/bridge.sock"
	if got != want {
		t.Fatalf("bridgeSocketPath = %q, want %q", got, want)
	}
}

func TestRunSettingsDefaultSocketMatchesBridgeFolder(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", "/run/user/1000")
	t.Setenv("EDS_CONTROL_SOCKET", "")
	hubSock := defaultRuntimeSocket()
	if hubSock != "/run/user/1000/enhanced-dualsense/control.sock" {
		t.Fatalf("defaultRuntimeSocket = %q", hubSock)
	}
	if got := bridgeSocketPath(hubSock); got != "/run/user/1000/enhanced-dualsense/bridge.sock" {
		t.Fatalf("bridge socket = %q", got)
	}
	t.Setenv("EDS_CONTROL_SOCKET", "/tmp/custom/control.sock")
	if got := bridgeSocketPath(defaultRuntimeSocket()); got != "/tmp/custom/bridge.sock" {
		t.Fatalf("custom control socket bridge path = %q", got)
	}
}

func TestPrepareSocketDirFixesPermissions(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "enhanced-dualsense")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := prepareSocketDir(dir); err != nil {
		t.Fatalf("prepareSocketDir: %v", err)
	}
	st, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o700 {
		t.Fatalf("dir mode = %04o, want 0700", st.Mode().Perm())
	}
}

func TestRemoveStaleSocketRemovesDeadSocket(t *testing.T) {
	p := filepath.Join(t.TempDir(), "bridge.sock")
	ln, err := net.Listen("unix", p)
	if err != nil {
		t.Fatal(err)
	}
	ln.(*net.UnixListener).SetUnlinkOnClose(false)
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(p); err != nil {
		t.Fatalf("stale socket missing: %v", err)
	}
	removed, err := removeStaleSocket(p, "bridge")
	if err != nil || !removed {
		t.Fatalf("removeStaleSocket(dead) = %v, %v; want true, nil", removed, err)
	}
	if _, err := os.Lstat(p); !os.IsNotExist(err) {
		t.Fatalf("dead socket still exists: %v", err)
	}
}

func TestRemoveStaleSocketKeepsActiveSocket(t *testing.T) {
	p := filepath.Join(t.TempDir(), "bridge.sock")
	ln, err := net.Listen("unix", p)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	removed, err := removeStaleSocket(p, "bridge")
	if err == nil || removed {
		t.Fatalf("removeStaleSocket(active) = %v, %v; want false, error", removed, err)
	}
	if _, statErr := os.Lstat(p); statErr != nil {
		t.Fatalf("active socket was removed: %v", statErr)
	}
}

func TestRemoveStaleSocketRejectsNonSocket(t *testing.T) {
	p := filepath.Join(t.TempDir(), "bridge.sock")
	if err := os.WriteFile(p, []byte("not a socket"), 0o600); err != nil {
		t.Fatal(err)
	}
	removed, err := removeStaleSocket(p, "bridge")
	if err == nil || removed {
		t.Fatalf("removeStaleSocket(file) = %v, %v; want false, error", removed, err)
	}
	if _, statErr := os.Lstat(p); statErr != nil {
		t.Fatalf("regular file was removed: %v", statErr)
	}
}
