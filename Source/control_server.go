//go:build linux

package main

// Local control interface for the Linux Bridge.
//
// The optional Qt GUI (through the hub) and command-line tools can talk to a
// running Bridge over a Unix domain socket. One request line of JSON is sent
// per connection; one response line of JSON comes back. The server is started
// only when --control-socket PATH is passed, so normal terminal use is
// unchanged. The haptic engine, mixer and trigger encoder are not modified by
// this file: commands only read state or update the GUI override layer.

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type controlController struct {
	Connected bool   `json:"connected"`
	Product   string `json:"product"`
	Path      string `json:"path"`
	ProductID string `json:"product_id"`
	Transport string `json:"transport"`
}

type controlBeamNG struct {
	TelemetryConnected bool  `json:"telemetry_connected"`
	LastPacketAgeMS    int64 `json:"last_packet_age_ms"`
}

type controlHaptics struct {
	BlockRMS   float64 `json:"block_rms"`
	BlockPeak  float64 `json:"block_peak"`
	NonSilent  int     `json:"non_silent"`
	Voices     int     `json:"voices"`
	QueueFrame int     `json:"queue_frames"`
}

type controlTriggers struct {
	L2Mode          int `json:"l2_mode"`
	L2StartStrength int `json:"l2_start_strength"`
	L2EndStrength   int `json:"l2_end_strength"`
	L2Amplitude     int `json:"l2_amplitude"`
	R2Mode          int `json:"r2_mode"`
	R2StartStrength int `json:"r2_start_strength"`
	R2EndStrength   int `json:"r2_end_strength"`
	R2Amplitude     int `json:"r2_amplitude"`
}

type controlLighting struct {
	LEDStatus string `json:"led_status"`
	RGB       [3]int `json:"rgb"`
}

type controlSpeaker struct {
	Enabled bool `json:"enabled"`
	Volume  int  `json:"volume"`
}

type controlDiagnostics struct {
	HIDWrites         uint64  `json:"hid_writes"`
	HIDKeepAlive      uint64  `json:"hid_keepalive_writes"`
	AudioBufferMS     float64 `json:"audio_buffer_ms"`
	AudioErrors       uint64  `json:"audio_errors"`
	ConfigDir         string  `json:"config_dir"`
	UptimeSeconds     int64   `json:"uptime_seconds"`
	OverridesPath     string  `json:"override_path"`
	OverrideSummary   string  `json:"override_summary"`
	HIDControllerStat string  `json:"hid_controller_status"`
}

type controlStatus struct {
	Kind           string             `json:"kind"`
	Version        string             `json:"version"`
	Transport      string             `json:"transport"`
	Controller     controlController  `json:"controller"`
	BeamNG         controlBeamNG      `json:"beamng"`
	Haptics        controlHaptics     `json:"haptics"`
	Triggers       controlTriggers    `json:"triggers"`
	Lighting       controlLighting    `json:"lighting"`
	Speaker        controlSpeaker     `json:"speaker"`
	Settings       userSettings       `json:"settings"`
	Override       guiOverride        `json:"override"`
	OverrideActive bool               `json:"override_active"`
	Diagnostics    controlDiagnostics `json:"diagnostics"`
	Errors         []string           `json:"errors"`
	UpdatedMS      int64              `json:"updated_ms"`
}

type controlRequest struct {
	ID       string       `json:"id"`
	Cmd      string       `json:"cmd"`
	Override *guiOverride `json:"override"`
}

type controlResponse struct {
	ID    string `json:"id,omitempty"`
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
	*controlStatus
}

type controlServer struct {
	path     string
	listener net.Listener
	started  time.Time
	shutdown func()
	identity os.FileInfo

	mu     sync.Mutex
	status controlStatus
	errors []string
	closed bool
}

const maxControlErrors = 12

// controlSocketAlive reports whether a process is listening on path right now.
func controlSocketAlive(path string, timeout time.Duration) bool {
	conn, err := net.DialTimeout("unix", path, timeout)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// socketOwnsPath reports whether the socket file at path is still the one this
// process created. It stops a closing bridge from deleting a socket that a
// newer bridge has already created.
func socketOwnsPath(identity os.FileInfo, path string) bool {
	if identity == nil {
		return false
	}
	st, err := os.Lstat(path)
	if err != nil {
		return false
	}
	return os.SameFile(identity, st)
}

// prepareControlSocketDir creates the socket folder with owner-only permissions
// (0700) and returns a short description for diagnostics.
func prepareControlSocketDir(dir string) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create control socket directory %s: %w", dir, err)
	}
	st, err := os.Stat(dir)
	if err != nil {
		return "", fmt.Errorf("stat control socket directory %s: %w", dir, err)
	}
	if !st.IsDir() {
		return "", fmt.Errorf("control socket parent path is not a directory: %s", dir)
	}
	if st.Mode().Perm() != 0o700 {
		if err := os.Chmod(dir, 0o700); err != nil {
			return "", fmt.Errorf("control socket directory %s has mode %04o and cannot be set to 0700: %w", dir, st.Mode().Perm(), err)
		}
		fmt.Printf("Control socket directory mode fixed: %s (was %04o, now 0700)\n", dir, st.Mode().Perm())
	}
	return fmt.Sprintf("%s (mode 0700)", dir), nil
}

// removeStaleControlSocket removes a leftover socket file when no process is
// listening on it. An active socket is never removed.
func removeStaleControlSocket(path string) (bool, error) {
	st, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, fmt.Errorf("stat control socket %s: %w", path, err)
	}
	if st.Mode()&os.ModeSocket == 0 {
		return false, fmt.Errorf("control socket path exists and is not a socket: %s", path)
	}
	if controlSocketAlive(path, 300*time.Millisecond) {
		return false, fmt.Errorf("control socket %s is in use by another running bridge", path)
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return false, fmt.Errorf("remove stale control socket %s: %w", path, err)
	}
	return true, nil
}

func startControlServer(path string, shutdown func()) (*controlServer, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("empty control socket path")
	}
	dirInfo, err := prepareControlSocketDir(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	fmt.Println("Control socket directory:", dirInfo)
	if removed, err := removeStaleControlSocket(path); err != nil {
		return nil, err
	} else if removed {
		fmt.Println("Removed stale control socket:", path)
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		return nil, fmt.Errorf("listen unix %s: %w", path, err)
	}
	// We remove the socket file ourselves and only when it is still ours.
	// Go's default unlink-on-close would delete a newer bridge's socket.
	if ul, ok := ln.(*net.UnixListener); ok {
		ul.SetUnlinkOnClose(false)
	}
	identity, _ := os.Lstat(path)
	if err := os.Chmod(path, 0o600); err != nil {
		_ = ln.Close()
		if socketOwnsPath(identity, path) {
			_ = os.Remove(path)
		}
		return nil, fmt.Errorf("set control socket permissions %s: %w", path, err)
	}
	c := &controlServer{path: path, listener: ln, started: time.Now(), shutdown: shutdown, identity: identity}
	c.status = controlStatus{
		Kind:      "bridge",
		Version:   bridgeDisplayVersion,
		Settings:  currentUserSettings(),
		Override:  currentGUIOverride(),
		Errors:    []string{},
		UpdatedMS: time.Now().UnixMilli(),
	}
	fmt.Printf("Bridge control socket ready: %s (mode 0600)\n", path)
	go c.acceptLoop()
	return c, nil
}

func (c *controlServer) close() {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	c.mu.Unlock()
	_ = c.listener.Close()
	if socketOwnsPath(c.identity, c.path) {
		if err := os.Remove(c.path); err == nil {
			fmt.Println("Bridge control socket closed:", c.path)
		}
	} else {
		fmt.Println("Bridge control socket left in place (owned by another process):", c.path)
	}
}

func (c *controlServer) addError(message string) {
	if c == nil || strings.TrimSpace(message) == "" {
		return
	}
	line := fmt.Sprintf("%s %s", time.Now().Format("15:04:05"), message)
	c.mu.Lock()
	c.errors = append(c.errors, line)
	if len(c.errors) > maxControlErrors {
		c.errors = append([]string(nil), c.errors[len(c.errors)-maxControlErrors:]...)
	}
	c.mu.Unlock()
}

func (c *controlServer) setSnapshot(s controlStatus) {
	if c == nil {
		return
	}
	s.Kind = "bridge"
	s.Version = bridgeDisplayVersion
	s.Override = currentGUIOverride()
	s.OverrideActive = !s.Override.empty()
	s.Diagnostics.ConfigDir = platformConfigDir()
	s.Diagnostics.OverridesPath = guiOverridePath()
	s.Diagnostics.OverrideSummary = guiOverrideSummary(s.Override)
	s.Diagnostics.UptimeSeconds = int64(time.Since(c.started).Seconds())
	c.mu.Lock()
	s.Errors = append([]string(nil), c.errors...)
	if s.Diagnostics.HIDControllerStat == "" {
		s.Diagnostics.HIDControllerStat = c.status.Diagnostics.HIDControllerStat
	}
	if s.Diagnostics.AudioBufferMS == 0 {
		s.Diagnostics.AudioBufferMS = c.status.Diagnostics.AudioBufferMS
	}
	if s.Diagnostics.AudioErrors == 0 {
		s.Diagnostics.AudioErrors = c.status.Diagnostics.AudioErrors
	}
	s.UpdatedMS = time.Now().UnixMilli()
	c.status = s
	c.mu.Unlock()
}

func (c *controlServer) snapshot() controlStatus {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.status
	s.Errors = append([]string(nil), c.errors...)
	s.UpdatedMS = time.Now().UnixMilli()
	return s
}

func (c *controlServer) acceptLoop() {
	for {
		conn, err := c.listener.Accept()
		if err != nil {
			c.mu.Lock()
			closed := c.closed
			c.mu.Unlock()
			if closed {
				return
			}
			continue
		}
		go c.handleConn(conn)
	}
}

func writeControlLine(conn net.Conn, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		return
	}
	data = append(data, '\n')
	_, _ = conn.Write(data)
}

func (c *controlServer) handleConn(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	reader := bufio.NewReaderSize(conn, 64*1024)
	line, err := reader.ReadBytes('\n')
	if err != nil && len(line) == 0 {
		return
	}
	var req controlRequest
	if err := json.Unmarshal(line, &req); err != nil {
		writeControlLine(conn, controlResponse{OK: false, Error: "invalid request JSON"})
		return
	}
	respond := func(status *controlStatus, errText string) {
		writeControlLine(conn, controlResponse{ID: req.ID, OK: errText == "", Error: errText, controlStatus: status})
	}
	switch req.Cmd {
	case "ping", "status":
		s := c.snapshot()
		respond(&s, "")
	case "set_override":
		if req.Override == nil {
			respond(nil, "missing override object")
			return
		}
		if err := setGUIOverride(*req.Override); err != nil {
			c.addError("set_override failed: " + err.Error())
			respond(nil, err.Error())
			return
		}
		s := c.snapshot()
		respond(&s, "")
	case "clear_override":
		if err := clearGUIOverride(); err != nil {
			c.addError("clear_override failed: " + err.Error())
			respond(nil, err.Error())
			return
		}
		s := c.snapshot()
		respond(&s, "")
	case "shutdown":
		writeControlLine(conn, controlResponse{ID: req.ID, OK: true, Error: ""})
		if c.shutdown != nil {
			go c.shutdown()
		}
	default:
		respond(nil, "unknown command: "+req.Cmd)
	}
}
