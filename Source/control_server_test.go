//go:build linux

package main

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func pingControlSocket(t *testing.T, path string) map[string]any {
	t.Helper()
	conn, err := net.DialTimeout("unix", path, 400*time.Millisecond)
	if err != nil {
		t.Fatalf("dial %s: %v", path, err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(time.Second))
	if _, err := conn.Write([]byte(`{"id":"t","cmd":"ping"}` + "\n")); err != nil {
		t.Fatalf("write to %s: %v", path, err)
	}
	buf := make([]byte, 64*1024)
	n, err := conn.Read(buf)
	if err != nil {
		t.Fatalf("read from %s: %v", path, err)
	}
	var out map[string]any
	if err := json.Unmarshal(buf[:n], &out); err != nil {
		t.Fatalf("reply from %s is not JSON: %v", path, err)
	}
	return out
}

func makeDeadSocket(t *testing.T, path string) {
	t.Helper()
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatalf("listen %s: %v", path, err)
	}
	ln.(*net.UnixListener).SetUnlinkOnClose(false)
	if err := ln.Close(); err != nil {
		t.Fatalf("close %s: %v", path, err)
	}
	if _, err := os.Lstat(path); err != nil {
		t.Fatalf("stale socket was not left behind: %v", err)
	}
}

func TestControlSocketLifecycle(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "enhanced-dualsense")
	path := filepath.Join(dir, "bridge.sock")
	srv, err := startControlServer(path, nil)
	if err != nil {
		t.Fatalf("startControlServer: %v", err)
	}
	stDir, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("stat dir: %v", err)
	}
	if stDir.Mode().Perm() != 0o700 {
		t.Fatalf("socket directory mode = %04o, want 0700", stDir.Mode().Perm())
	}
	stSock, err := os.Lstat(path)
	if err != nil {
		t.Fatalf("stat socket: %v", err)
	}
	if stSock.Mode()&os.ModeSocket == 0 {
		t.Fatalf("control path is not a socket")
	}
	if stSock.Mode().Perm() != 0o600 {
		t.Fatalf("socket mode = %04o, want 0600", stSock.Mode().Perm())
	}
	reply := pingControlSocket(t, path)
	if reply["ok"] != true || reply["kind"] != "bridge" {
		t.Fatalf("unexpected ping reply: %v", reply)
	}
	srv.close()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("socket still exists after close: %v", err)
	}
}

func TestControlSocketFixesDirectoryPermissions(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "enhanced-dualsense")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "bridge.sock")
	srv, err := startControlServer(path, nil)
	if err != nil {
		t.Fatalf("startControlServer: %v", err)
	}
	defer srv.close()
	st, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o700 {
		t.Fatalf("socket directory mode = %04o, want 0700 after repair", st.Mode().Perm())
	}
}

func TestControlSocketReplacesStaleSocket(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "run")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "bridge.sock")
	makeDeadSocket(t, path)
	srv, err := startControlServer(path, nil)
	if err != nil {
		t.Fatalf("startControlServer with stale socket: %v", err)
	}
	defer srv.close()
	reply := pingControlSocket(t, path)
	if reply["ok"] != true {
		t.Fatalf("new socket does not answer: %v", reply)
	}
}

func TestControlSocketRefusesActiveSocket(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "run")
	path := filepath.Join(dir, "bridge.sock")
	first, err := startControlServer(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer first.close()
	if _, err := startControlServer(path, nil); err == nil {
		t.Fatalf("second bridge on the same active socket was accepted")
	}
	if _, err := os.Lstat(path); err != nil {
		t.Fatalf("active socket was removed: %v", err)
	}
	reply := pingControlSocket(t, path)
	if reply["ok"] != true {
		t.Fatalf("first socket stopped answering: %v", reply)
	}
}

func TestControlSocketCloseKeepsNewOwner(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "run")
	path := filepath.Join(dir, "bridge.sock")
	first, err := startControlServer(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate a replacement socket created after the old path was unlinked.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	second, err := startControlServer(path, nil)
	if err != nil {
		first.close()
		t.Fatal(err)
	}
	defer second.close()
	first.close()
	if _, err := os.Lstat(path); err != nil {
		t.Fatalf("closing the old bridge removed the new socket: %v", err)
	}
	reply := pingControlSocket(t, path)
	if reply["ok"] != true {
		t.Fatalf("new socket does not answer after old bridge closed: %v", reply)
	}
}
