//go:build linux

// Command enhanced-dualsense-hub is the small supervisor that sits between the
// optional Qt GUI and the Go haptic bridge processes.
//
//   - It owns one local Unix control socket for the GUI / CLI.
//   - It scans hidraw for a DualSense (USB first, then Bluetooth).
//   - It starts the matching bridge binary with --launcher-auto and a private
//     control socket, polls its status, and restarts it when the controller
//     disconnects and comes back.
//   - It runs in the foreground from a terminal, or detached with --daemon.
//
// The haptic engine, mixer, trigger encoder and the BeamNG telemetry protocol
// live in the bridge binaries and are not changed here.
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const hubVersion = "1.0.2"

const (
	exitControllerDisconnected = 10
	exitTransportNotReady      = 11
	exitControlSocketFailed    = 12
	spawnCooldown              = 1500 * time.Millisecond
	bridgeSocketWarnAfter      = 3 * time.Second
	bridgeSocketKillAfter      = 10 * time.Second
	maxLogLines                = 60
	maxHubErrors               = 12
)

type options struct {
	socket      string
	usbBin      string
	btBin       string
	configDir   string
	resDir      string
	daemon      bool
	daemonChild bool
	verbose     bool
	status      bool
	logFile     string
}

type controllerInfo struct {
	Present   bool   `json:"present"`
	Transport string `json:"transport"`
	Product   string `json:"product"`
	Path      string `json:"path"`
	ProductID string `json:"product_id"`
}

type resourceInfo struct {
	ResourceDir        string `json:"resource_dir"`
	ConfigDir          string `json:"config_dir"`
	OverridePath       string `json:"override_path"`
	ModZip             string `json:"mod_zip"`
	UdevRule           string `json:"udev_rule"`
	UdevInstalled      bool   `json:"udev_installed"`
	BeamNGModsDir      string `json:"beamng_mods_dir"`
	BeamNGModInstalled bool   `json:"beamng_mod_installed"`
}

type hubInfo struct {
	PID          int    `json:"pid"`
	Socket       string `json:"socket"`
	BridgeSocket string `json:"bridge_socket"`
	LogFile      string `json:"log_file"`
}

type hubStatus struct {
	ID             string          `json:"id,omitempty"`
	OK             bool            `json:"ok"`
	Error          string          `json:"error,omitempty"`
	Kind           string          `json:"kind"`
	Version        string          `json:"version"`
	State          string          `json:"state"`
	StateDetail    string          `json:"state_detail"`
	UserStopped    bool            `json:"user_stopped"`
	Transport      string          `json:"transport"`
	Controller     controllerInfo  `json:"controller"`
	Bridge         json.RawMessage `json:"bridge"`
	Override       json.RawMessage `json:"override"`
	OverrideActive bool            `json:"override_active"`
	Errors         []string        `json:"errors"`
	Log            []string        `json:"log"`
	Resources      resourceInfo    `json:"resources"`
	Hub            hubInfo         `json:"hub"`
	UpdatedMS      int64           `json:"updated_ms"`
}

type hubRequest struct {
	ID       string          `json:"id"`
	Cmd      string          `json:"cmd"`
	Override json.RawMessage `json:"override"`
}

type bridgeStatusLite struct {
	OK         bool   `json:"ok"`
	Transport  string `json:"transport"`
	Controller struct {
		Connected bool   `json:"connected"`
		Product   string `json:"product"`
		Path      string `json:"path"`
		ProductID string `json:"product_id"`
		Transport string `json:"transport"`
	} `json:"controller"`
}

// ringWriter keeps the last lines of bridge output for diagnostics.
type ringWriter struct {
	mu      sync.Mutex
	lines   []string
	partial string
}

func (w *ringWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	text := w.partial + string(p)
	parts := strings.Split(text, "\n")
	w.partial = parts[len(parts)-1]
	for _, line := range parts[:len(parts)-1] {
		w.appendLocked(line)
	}
	return len(p), nil
}

func (w *ringWriter) appendLocked(line string) {
	line = strings.TrimRight(line, "\r")
	if strings.TrimSpace(line) == "" {
		return
	}
	w.lines = append(w.lines, line)
	if len(w.lines) > maxLogLines {
		w.lines = append([]string(nil), w.lines[len(w.lines)-maxLogLines:]...)
	}
}

func (w *ringWriter) add(line string) {
	w.mu.Lock()
	w.appendLocked(line)
	w.mu.Unlock()
}

func (w *ringWriter) tail() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]string(nil), w.lines...)
}

type hub struct {
	opts options

	mu             sync.Mutex
	state          string
	stateDetail    string
	userStopped    bool
	hadConnection  bool
	controller     controllerInfo
	child          *exec.Cmd
	childTransport string
	childSock      string
	childExit      chan error
	childPID       int
	childReady     bool
	childSpawnAt   time.Time
	childWaitLog   bool
	childKillTried bool
	childLastErr   string
	childLogSeen   bool
	bridge         json.RawMessage
	errors         []string
	lastSpawn      time.Time
	lastStatusOK   time.Time

	pendingForward []byte
	pendingLogged  bool

	ring *ringWriter

	listener     net.Listener
	sockIdentity os.FileInfo
	done         chan struct{}
	stopOnce     sync.Once
	logFile      io.Closer
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func defaultConfigDir() string {
	if v := strings.TrimSpace(os.Getenv("EDS_CONFIG_DIR")); v != "" {
		return v
	}
	if v := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); v != "" {
		return filepath.Join(v, "enhanced-dualsense")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "enhanced-dualsense")
}

func defaultRuntimeSocket() string {
	if v := strings.TrimSpace(os.Getenv("EDS_CONTROL_SOCKET")); v != "" {
		return v
	}
	if v := strings.TrimSpace(os.Getenv("XDG_RUNTIME_DIR")); v != "" {
		return filepath.Join(v, "enhanced-dualsense", "control.sock")
	}
	return filepath.Join(os.TempDir(), fmt.Sprintf("enhanced-dualsense-%d", os.Getuid()), "control.sock")
}

// bridgeSocketPath returns the private control socket of the bridge child. It
// is always in the same folder as the hub control socket, so the GUI, the hub
// and the bridge agree on one path.
func bridgeSocketPath(hubSock string) string {
	return filepath.Join(filepath.Dir(hubSock), "bridge.sock")
}

func defaultStateLogFile() string {
	if v := strings.TrimSpace(os.Getenv("XDG_STATE_HOME")); v != "" {
		return filepath.Join(v, "enhanced-dualsense", "hub.log")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "state", "enhanced-dualsense", "hub.log")
}

func defaultResourceDir(exeDir string) string {
	if v := strings.TrimSpace(os.Getenv("EDS_RESOURCE_DIR")); v != "" {
		return v
	}
	for _, candidate := range []string{
		filepath.Join(exeDir, "..", "share", "enhanced-dualsense"),
		filepath.Join(exeDir, "..", "..", "dist", "share", "enhanced-dualsense"),
		filepath.Join(exeDir, "..", "..", "Resources"),
	} {
		if st, err := os.Stat(candidate); err == nil && st.IsDir() {
			return filepath.Clean(candidate)
		}
	}
	return filepath.Clean(filepath.Join(exeDir, "..", "share", "enhanced-dualsense"))
}

// effectiveUserHome returns the home folder of the real (normal) user. When the
// hub was started through sudo, doas or pkexec, the invoking user's home is
// used. /root is never returned.
func effectiveUserHome() string {
	for _, env := range []string{"SUDO_USER", "DOAS_USER"} {
		if name := strings.TrimSpace(os.Getenv(env)); name != "" && name != "root" {
			if u, err := user.Lookup(name); err == nil && u.HomeDir != "" && u.HomeDir != "/root" {
				return u.HomeDir
			}
		}
	}
	if uid := strings.TrimSpace(os.Getenv("PKEXEC_UID")); uid != "" {
		if u, err := user.LookupId(uid); err == nil && u.HomeDir != "" && u.HomeDir != "/root" {
			return u.HomeDir
		}
	}
	if os.Geteuid() == 0 {
		return ""
	}
	home, _ := os.UserHomeDir()
	if home == "/root" {
		return ""
	}
	return home
}

func beamngModsDir() string {
	if v := strings.TrimSpace(os.Getenv("EDS_BEAMNG_MODS_DIR")); v != "" {
		return v
	}
	home := effectiveUserHome()
	if home == "" {
		return ""
	}
	return filepath.Join(home, ".local", "share", "BeamNG", "BeamNG.drive", "current", "mods")
}

func findModZip(resDir string) string {
	candidates := []string{
		filepath.Join(resDir, "Enhanced_PS5_DualSense_Haptics_BeamNG_Mod.zip"),
		filepath.Join(resDir, "Enhanced_PS5_DualSense_Haptics_Mod.zip"),
	}
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c
		}
	}
	matches, _ := filepath.Glob(filepath.Join(resDir, "*.zip"))
	if len(matches) > 0 {
		return matches[0]
	}
	return ""
}

func beamngModInstalled(modsDir string) bool {
	if modsDir == "" {
		return false
	}
	entries, err := os.ReadDir(modsDir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		name := strings.ToLower(e.Name())
		if strings.HasSuffix(name, ".zip") && strings.Contains(name, "dualsense") && strings.Contains(name, "enhanced") {
			return validZipFile(filepath.Join(modsDir, e.Name()))
		}
	}
	return false
}

func validZipFile(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var head [2]byte
	if _, err := f.Read(head[:]); err != nil {
		return false
	}
	return head[0] == 'P' && head[1] == 'K'
}

func udevRulePath() string {
	if v := strings.TrimSpace(os.Getenv("EDS_UDEV_RULE_PATH")); v != "" {
		return v
	}
	return "/etc/udev/rules.d/70-dualsense-bridge.rules"
}

// udevRuleInstalled is true only when the installed rule exists and (when the
// bundled rule is available) has the same content as the bundled rule.
func udevRuleInstalled(resDir, rule string) bool {
	installed, err := os.ReadFile(rule)
	if err != nil {
		return false
	}
	bundled, err := os.ReadFile(filepath.Join(resDir, "scripts", "70-dualsense-bridge.rules"))
	if err != nil {
		return true
	}
	return string(installed) == string(bundled)
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func scanControllers() []controllerInfo {
	// Test hook: pretend a controller is attached without hardware. Used by the
	// hub/bridge integration test and for UI development.
	if sim := strings.TrimSpace(os.Getenv("EDS_HUB_SIMULATE_CONTROLLER")); sim != "" {
		info := controllerInfo{Present: true, Transport: "USB", Product: "DualSense Wireless Controller (simulated)", Path: "/dev/hidraw-sim", ProductID: "0x0CE6"}
		if strings.EqualFold(sim, "bluetooth") {
			info.Transport = "Bluetooth"
		}
		return []controllerInfo{info}
	}
	entries, err := os.ReadDir("/sys/class/hidraw")
	if err != nil {
		return nil
	}
	var out []controllerInfo
	for _, e := range entries {
		name := e.Name()
		data, err := os.ReadFile(filepath.Join("/sys/class/hidraw", name, "device", "uevent"))
		if err != nil {
			continue
		}
		var vid, pid int64 = -1, -1
		product := ""
		transport := ""
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "HID_ID=") {
				parts := strings.Split(strings.TrimPrefix(line, "HID_ID="), ":")
				if len(parts) == 3 {
					bus, _ := strconv.ParseInt(parts[0], 16, 64)
					vid, _ = strconv.ParseInt(parts[1], 16, 64)
					pid, _ = strconv.ParseInt(parts[2], 16, 64)
					switch bus {
					case 0x0003:
						transport = "USB"
					case 0x0005:
						transport = "Bluetooth"
					}
				}
			}
			if strings.HasPrefix(line, "HID_NAME=") {
				product = strings.TrimSpace(strings.TrimPrefix(line, "HID_NAME="))
			}
		}
		if vid != 0x054C || (pid != 0x0CE6 && pid != 0x0DF2) || transport == "" {
			continue
		}
		if product == "" {
			product = "DualSense Wireless Controller"
		}
		out = append(out, controllerInfo{
			Present:   true,
			Transport: transport,
			Product:   product,
			Path:      "/dev/" + name,
			ProductID: fmt.Sprintf("0x%04X", pid),
		})
	}
	return out
}

func pickDevice(devs []controllerInfo) *controllerInfo {
	var usb, bt *controllerInfo
	for i := range devs {
		switch devs[i].Transport {
		case "USB":
			if usb == nil {
				usb = &devs[i]
			}
		case "Bluetooth":
			if bt == nil {
				bt = &devs[i]
			}
		}
	}
	if usb != nil {
		return usb
	}
	return bt
}

func newHub(opts options) *hub {
	sw := &ringWriter{}
	h := &hub{
		opts:   opts,
		ring:   sw,
		state:  "waiting",
		bridge: json.RawMessage("null"),
		done:   make(chan struct{}),
	}
	h.stateDetail = "Connect a DualSense controller over USB or Bluetooth."
	h.log("hub " + hubVersion + " started (socket " + opts.socket + ")")
	return h
}

func (h *hub) log(message string) {
	line := fmt.Sprintf("%s %s", time.Now().Format("15:04:05"), message)
	h.ring.add(line)
	fmt.Fprintln(os.Stdout, line)
}

func (h *hub) addErrorLocked(message string) {
	line := fmt.Sprintf("%s %s", time.Now().Format("15:04:05"), message)
	h.errors = append(h.errors, line)
	if len(h.errors) > maxHubErrors {
		h.errors = append([]string(nil), h.errors[len(h.errors)-maxHubErrors:]...)
	}
	h.ring.add(line)
	fmt.Fprintln(os.Stdout, line)
}

func roundTrip(sock string, request []byte, timeout time.Duration) ([]byte, error) {
	conn, err := net.DialTimeout("unix", sock, timeout)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	request = append(bytesTrimRight(request), '\n')
	if _, err := conn.Write(request); err != nil {
		return nil, err
	}
	reader := bufio.NewReaderSize(conn, 256*1024)
	line, err := reader.ReadBytes('\n')
	if err != nil && len(line) == 0 {
		return nil, err
	}
	return line, nil
}

func bytesTrimRight(b []byte) []byte {
	return []byte(strings.TrimRight(string(b), "\r\n"))
}

// prepareSocketDir creates the runtime socket folder with owner-only
// permissions (0700) and repairs wrong permissions when possible.
func prepareSocketDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create socket directory %s: %w", dir, err)
	}
	st, err := os.Stat(dir)
	if err != nil {
		return fmt.Errorf("stat socket directory %s: %w", dir, err)
	}
	if !st.IsDir() {
		return fmt.Errorf("socket directory path is not a directory: %s", dir)
	}
	if st.Mode().Perm() != 0o700 {
		if err := os.Chmod(dir, 0o700); err != nil {
			return fmt.Errorf("socket directory %s has mode %04o and cannot be set to 0700: %w", dir, st.Mode().Perm(), err)
		}
	}
	return nil
}

func socketDirInfo(dir string) string {
	st, err := os.Stat(dir)
	if err != nil {
		return dir + " (missing)"
	}
	return fmt.Sprintf("%s (mode %04o)", dir, st.Mode().Perm())
}

// removeStaleSocket removes a leftover socket file only when no process is
// listening on it. An active socket is never removed.
func removeStaleSocket(path, what string) (bool, error) {
	st, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, fmt.Errorf("stat %s socket %s: %w", what, path, err)
	}
	if st.Mode()&os.ModeSocket == 0 {
		return false, fmt.Errorf("%s socket path exists and is not a socket: %s", what, path)
	}
	if conn, derr := net.DialTimeout("unix", path, 300*time.Millisecond); derr == nil {
		_ = conn.Close()
		return false, fmt.Errorf("%s socket %s is in use by another running process", what, path)
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return false, fmt.Errorf("remove stale %s socket %s: %w", what, path, err)
	}
	return true, nil
}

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

func (h *hub) spawnChildLocked(dev controllerInfo) {
	binName := "enhanced-dualsense-usb"
	if dev.Transport == "Bluetooth" {
		binName = "enhanced-dualsense-bluetooth"
	}
	var binPath string
	if dev.Transport == "Bluetooth" {
		binPath = h.opts.btBin
	} else {
		binPath = h.opts.usbBin
	}
	if binPath == "" || !fileExists(binPath) {
		h.state = "error"
		h.stateDetail = "Bridge binary not found: " + binPath
		h.lastSpawn = time.Now()
		h.addErrorLocked(h.stateDetail)
		return
	}
	h.lastSpawn = time.Now()
	childSock := bridgeSocketPath(h.opts.socket)
	if removed, err := removeStaleSocket(childSock, "bridge"); err != nil {
		h.state = "error"
		h.stateDetail = "Cannot use bridge control socket: " + err.Error()
		h.addErrorLocked(h.stateDetail)
		return
	} else if removed {
		h.log("removed stale bridge socket " + childSock)
	}
	cmd := exec.Command(binPath, "--launcher-auto", "--control-socket", childSock)
	env := os.Environ()
	env = append(env, "EDS_CONFIG_DIR="+h.opts.configDir)
	cmd.Env = env
	writer := io.MultiWriter(h.ring, os.Stdout)
	cmd.Stdout = writer
	cmd.Stderr = writer
	if err := cmd.Start(); err != nil {
		h.state = "error"
		h.stateDetail = "Unable to start bridge: " + err.Error()
		h.addErrorLocked(h.stateDetail)
		return
	}
	exitCh := make(chan error, 1)
	go func() { exitCh <- cmd.Wait() }()
	h.child = cmd
	h.childPID = cmd.Process.Pid
	h.childExit = exitCh
	h.childTransport = dev.Transport
	h.childSock = childSock
	h.childReady = false
	h.childSpawnAt = time.Now()
	h.childWaitLog = false
	h.childKillTried = false
	h.childLastErr = ""
	h.pendingForward = nil
	h.pendingLogged = false
	h.bridge = json.RawMessage("null")
	h.lastStatusOK = time.Time{}
	h.state = "starting"
	h.stateDetail = "Starting the haptics bridge over " + dev.Transport + "…"
	h.log(fmt.Sprintf("started %s (pid %d) for %s; control socket %s", binName, cmd.Process.Pid, dev.Path, childSock))
}

// markBridgeReadyLocked is called when the bridge control socket answers for
// the first time. Commands that arrived during startup are sent now.
func (h *hub) markBridgeReadyLocked() {
	if h.childReady {
		return
	}
	h.childReady = true
	h.childLastErr = ""
	h.log(fmt.Sprintf("bridge control socket ready after %d ms (pid %d, socket %s)",
		time.Since(h.childSpawnAt).Milliseconds(), h.childPID, h.childSock))
	if len(h.pendingForward) == 0 {
		return
	}
	payload := h.pendingForward
	h.pendingForward = nil
	if _, err := roundTrip(h.childSock, payload, 400*time.Millisecond); err != nil {
		h.pendingForward = payload
		h.log("queued bridge command failed on " + h.childSock + ": " + err.Error())
		return
	}
	h.log("queued bridge command delivered after the control socket became ready")
}

func (h *hub) stopChildLocked() {
	if h.child == nil {
		return
	}
	pid := h.childPID
	sock := h.childSock
	if sock != "" && h.childReady {
		if _, err := roundTrip(sock, []byte(`{"id":"hub-stop","cmd":"shutdown"}`), 400*time.Millisecond); err != nil {
			h.log("shutdown command to bridge socket " + sock + " failed: " + err.Error())
		}
	} else if sock != "" {
		h.log("bridge control socket not ready yet; skipping shutdown command (" + sock + ")")
	}
	ch := h.childExit
	waitCh := func(d time.Duration) bool {
		if ch == nil {
			return true
		}
		select {
		case <-ch:
			return true
		case <-time.After(d):
			return false
		}
	}
	stopped := waitCh(900 * time.Millisecond)
	if !stopped && h.child.Process != nil {
		_ = h.child.Process.Signal(syscall.SIGTERM)
		stopped = waitCh(700 * time.Millisecond)
		if !stopped {
			_ = h.child.Process.Kill()
			if ch != nil {
				select {
				case <-ch:
				case <-time.After(500 * time.Millisecond):
				}
			}
		}
	}
	if stopped {
		h.log(fmt.Sprintf("bridge stopped (pid %d)", pid))
	} else {
		h.log(fmt.Sprintf("bridge did not stop cleanly (pid %d); it was killed", pid))
	}
	if sock != "" {
		if removed, err := removeStaleSocket(sock, "bridge"); err != nil {
			h.log("bridge socket cleanup skipped: " + err.Error())
		} else if removed {
			h.log("removed stale bridge socket " + sock)
		}
	}
	h.child = nil
	h.childExit = nil
	h.childPID = 0
	h.childSock = ""
	h.childReady = false
	h.childSpawnAt = time.Time{}
	h.childWaitLog = false
	h.childKillTried = false
	h.childLastErr = ""
	h.pendingForward = nil
	h.pendingLogged = false
	h.bridge = json.RawMessage("null")
}

func (h *hub) handleExitLocked(werr error, now time.Time) {
	code := 0
	if werr != nil {
		var ee *exec.ExitError
		if errors.As(werr, &ee) {
			code = ee.ExitCode()
		} else {
			code = -1
		}
	}
	pid := h.childPID
	transport := h.childTransport
	sock := h.childSock
	ready := h.childReady
	h.child = nil
	h.childExit = nil
	h.childPID = 0
	h.childSock = ""
	h.childReady = false
	h.childSpawnAt = time.Time{}
	h.childWaitLog = false
	h.childKillTried = false
	h.childLastErr = ""
	h.pendingForward = nil
	h.pendingLogged = false
	h.bridge = json.RawMessage("null")
	h.lastSpawn = now
	if werr != nil {
		h.log(fmt.Sprintf("bridge exited (pid %d, code %d, transport %s, socket ready=%t)", pid, code, transport, ready))
	} else {
		h.log(fmt.Sprintf("bridge exited normally (pid %d, transport %s, socket ready=%t)", pid, transport, ready))
	}
	if sock != "" {
		if removed, err := removeStaleSocket(sock, "bridge"); err != nil {
			h.log("bridge socket cleanup skipped: " + err.Error())
		} else if removed {
			h.log("removed stale bridge socket " + sock)
		}
	}
	if h.userStopped {
		h.state = "stopped"
		h.stateDetail = "Bridge stopped."
		return
	}
	switch code {
	case exitControllerDisconnected:
		h.hadConnection = true
		h.state = "reconnecting"
		h.stateDetail = "DualSense disconnected. Reconnect it over USB or Bluetooth."
		h.log("bridge reported controller disconnect")
	case exitTransportNotReady:
		h.state = "starting"
		h.stateDetail = "Controller found; waiting for the " + transport + " audio/haptics transport…"
		h.log("bridge transport not ready (exit 11); retrying")
	case exitControlSocketFailed:
		h.state = "error"
		h.stateDetail = "Bridge control socket could not be created; retrying…"
		h.addErrorLocked(fmt.Sprintf("bridge control socket could not be created (exit %d)", exitControlSocketFailed))
	case 4:
		h.state = "error"
		h.stateDetail = "UDP telemetry port is in use. Close other bridge instances; retrying…"
		h.addErrorLocked("telemetry UDP port busy")
	case 0:
		h.state = "reconnecting"
		h.stateDetail = "Bridge exited. Restarting…"
		h.log("bridge exited normally; restarting")
	default:
		detail := fmt.Sprintf("Bridge exited (code %d).", code)
		if code < 0 {
			detail = "Bridge process was ended by a signal."
		}
		h.addErrorLocked(detail)
		h.state = "reconnecting"
		h.stateDetail = detail + " Retrying…"
	}
}

func (h *hub) tick() {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := time.Now()

	if h.child != nil {
		select {
		case werr := <-h.childExit:
			h.handleExitLocked(werr, now)
		default:
		}
	}

	devs := scanControllers()
	chosen := pickDevice(devs)
	if chosen != nil {
		h.controller = *chosen
	} else {
		h.controller = controllerInfo{}
	}

	if h.userStopped {
		h.state = "stopped"
		h.stateDetail = "Bridge stopped."
		h.bridge = json.RawMessage("null")
		return
	}

	if h.child != nil {
		raw, err := roundTrip(h.childSock, []byte(`{"id":"hub","cmd":"status"}`), 350*time.Millisecond)
		if err == nil {
			var lite bridgeStatusLite
			if json.Unmarshal(raw, &lite) == nil && lite.OK {
				h.markBridgeReadyLocked()
				h.bridge = json.RawMessage(bytesTrimRight(raw))
				h.lastStatusOK = now
				had := h.state
				if lite.Controller.Connected {
					h.hadConnection = true
					h.state = "running"
					h.stateDetail = "Haptics active over " + lite.Transport + "."
					h.controller = controllerInfo{
						Present:   true,
						Transport: lite.Transport,
						Product:   lite.Controller.Product,
						Path:      lite.Controller.Path,
						ProductID: lite.Controller.ProductID,
					}
					if had != "running" {
						h.log("bridge running over " + lite.Transport)
					}
				}
			}
		} else if !h.childReady {
			h.childLastErr = err.Error()
			age := now.Sub(h.childSpawnAt)
			if age > bridgeSocketWarnAfter && !h.childWaitLog {
				h.childWaitLog = true
				h.addErrorLocked(fmt.Sprintf("bridge control socket %s not ready after %s: %v", h.childSock, age.Round(time.Second), err))
				h.stateDetail = "Bridge is starting; control socket is not ready yet…"
			}
			if age > bridgeSocketKillAfter && !h.childKillTried {
				h.childKillTried = true
				h.log(fmt.Sprintf("bridge did not open its control socket within %s (pid %d); stopping it", age.Round(time.Second), h.childPID))
				if h.child.Process != nil {
					_ = h.child.Process.Signal(syscall.SIGTERM)
				}
			}
		} else {
			h.childLastErr = err.Error()
			if h.state == "running" && now.Sub(h.lastStatusOK) > 2*time.Second {
				// The process is alive but its control socket stopped answering.
				h.state = "starting"
				h.stateDetail = "Bridge control socket is not answering: " + err.Error()
				h.log("bridge status request failed on " + h.childSock + ": " + err.Error())
			}
		}
		return
	}

	if chosen == nil {
		if h.hadConnection {
			h.state = "reconnecting"
			h.stateDetail = "DualSense disconnected. Reconnect it over USB or Bluetooth."
		} else {
			h.state = "waiting"
			h.stateDetail = "Connect a DualSense controller over USB or Bluetooth."
		}
		h.bridge = json.RawMessage("null")
		return
	}
	if now.Sub(h.lastSpawn) < spawnCooldown {
		return
	}
	h.spawnChildLocked(*chosen)
}

func (h *hub) resourcesLocked() resourceInfo {
	rule := udevRulePath()
	modsDir := beamngModsDir()
	return resourceInfo{
		ResourceDir:        h.opts.resDir,
		ConfigDir:          h.opts.configDir,
		OverridePath:       filepath.Join(h.opts.configDir, "gui_override.json"),
		ModZip:             findModZip(h.opts.resDir),
		UdevRule:           rule,
		UdevInstalled:      udevRuleInstalled(h.opts.resDir, rule),
		BeamNGModsDir:      modsDir,
		BeamNGModInstalled: beamngModInstalled(modsDir),
	}
}

func (h *hub) snapshotLocked() hubStatus {
	transport := ""
	if h.controller.Present {
		transport = h.controller.Transport
	}
	if transport == "" && h.bridge != nil {
		var lite bridgeStatusLite
		if json.Unmarshal(h.bridge, &lite) == nil {
			transport = lite.Transport
		}
	}
	bridge := h.bridge
	if len(bridge) == 0 {
		bridge = json.RawMessage("null")
	}
	override := json.RawMessage("null")
	overrideActive := false
	if data, err := os.ReadFile(filepath.Join(h.opts.configDir, "gui_override.json")); err == nil {
		if json.Valid(data) {
			override = json.RawMessage(bytesTrimRight(data))
			overrideActive = true
		}
	}
	return hubStatus{
		OK:             true,
		Kind:           "hub",
		Version:        hubVersion,
		State:          h.state,
		StateDetail:    h.stateDetail,
		UserStopped:    h.userStopped,
		Transport:      transport,
		Controller:     h.controller,
		Bridge:         bridge,
		Override:       override,
		OverrideActive: overrideActive,
		Errors:         append([]string(nil), h.errors...),
		Log:            h.ring.tail(),
		Resources:      h.resourcesLocked(),
		Hub: hubInfo{
			PID:          os.Getpid(),
			Socket:       h.opts.socket,
			BridgeSocket: bridgeSocketPath(h.opts.socket),
			LogFile:      h.opts.logFile,
		},
		UpdatedMS: time.Now().UnixMilli(),
	}
}

func writeOverrideFile(path string, raw json.RawMessage) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" || trimmed == "{}" {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		return fmt.Errorf("override must be a JSON object: %w", err)
	}
	data, err := json.MarshalIndent(obj, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func writeHubLine(conn net.Conn, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		return
	}
	data = append(data, '\n')
	_, _ = conn.Write(data)
}

func (h *hub) handleConn(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(4 * time.Second))
	reader := bufio.NewReaderSize(conn, 64*1024)
	line, err := reader.ReadBytes('\n')
	if err != nil && len(line) == 0 {
		return
	}
	var req hubRequest
	if err := json.Unmarshal(line, &req); err != nil {
		writeHubLine(conn, hubStatus{OK: false, Error: "invalid request JSON", UpdatedMS: time.Now().UnixMilli()})
		return
	}
	respond := func(st hubStatus, errText string) {
		st.ID = req.ID
		st.OK = errText == ""
		st.Error = errText
		writeHubLine(conn, st)
	}
	fail := func(errText string) {
		h.mu.Lock()
		writeHubLine(conn, hubStatus{ID: req.ID, OK: false, Error: errText, UpdatedMS: time.Now().UnixMilli()})
		h.mu.Unlock()
	}
	forwardToChild := func(payload []byte) {
		if h.child == nil || h.childSock == "" {
			return
		}
		if !h.childReady {
			// The bridge process exists, but its control socket is still
			// starting. Keep the latest command and send it when the socket
			// answers. The override file is already on disk.
			h.pendingForward = append([]byte(nil), payload...)
			if !h.pendingLogged {
				h.pendingLogged = true
				h.log("bridge control socket " + h.childSock + " is not ready yet; command queued until it is ready")
			}
			return
		}
		if _, err := roundTrip(h.childSock, payload, 400*time.Millisecond); err != nil {
			h.addErrorLocked("bridge command failed on " + h.childSock + ": " + err.Error())
		}
	}

	switch req.Cmd {
	case "ping", "status":
		h.mu.Lock()
		respond(h.snapshotLocked(), "")
		h.mu.Unlock()
	case "start":
		h.mu.Lock()
		h.userStopped = false
		if h.child == nil {
			h.lastSpawn = time.Time{}
			h.state = "waiting"
			h.stateDetail = "Starting the bridge…"
		}
		respond(h.snapshotLocked(), "")
		h.mu.Unlock()
		h.tick()
	case "stop":
		h.mu.Lock()
		h.userStopped = true
		h.stopChildLocked()
		h.state = "stopped"
		h.stateDetail = "Bridge stopped."
		h.bridge = json.RawMessage("null")
		respond(h.snapshotLocked(), "")
		h.mu.Unlock()
	case "restart":
		h.mu.Lock()
		h.userStopped = false
		h.stopChildLocked()
		h.lastSpawn = time.Time{}
		h.state = "waiting"
		h.stateDetail = "Restarting the bridge…"
		respond(h.snapshotLocked(), "")
		h.mu.Unlock()
		h.tick()
	case "set_override":
		raw := json.RawMessage(strings.TrimSpace(string(req.Override)))
		if len(raw) == 0 || string(raw) == "null" {
			fail("missing override object")
			return
		}
		overridePath := filepath.Join(h.opts.configDir, "gui_override.json")
		if err := writeOverrideFile(overridePath, raw); err != nil {
			fail(err.Error())
			return
		}
		h.mu.Lock()
		forwardToChild([]byte(`{"id":"hub","cmd":"set_override","override":` + string(raw) + `}`))
		respond(h.snapshotLocked(), "")
		h.mu.Unlock()
	case "clear_override":
		overridePath := filepath.Join(h.opts.configDir, "gui_override.json")
		if err := writeOverrideFile(overridePath, nil); err != nil {
			fail(err.Error())
			return
		}
		h.mu.Lock()
		forwardToChild([]byte(`{"id":"hub","cmd":"clear_override"}`))
		respond(h.snapshotLocked(), "")
		h.mu.Unlock()
	case "shutdown":
		h.mu.Lock()
		writeHubLine(conn, hubStatus{ID: req.ID, OK: true, UpdatedMS: time.Now().UnixMilli()})
		h.mu.Unlock()
		go h.stop()
	default:
		fail("unknown command: " + req.Cmd)
	}
}

func (h *hub) stop() {
	h.stopOnce.Do(func() {
		h.mu.Lock()
		h.userStopped = true
		h.stopChildLocked()
		h.mu.Unlock()
		if h.listener != nil {
			_ = h.listener.Close()
		}
		if socketOwnsPath(h.sockIdentity, h.opts.socket) {
			if err := os.Remove(h.opts.socket); err == nil {
				h.log("hub control socket removed " + h.opts.socket)
			}
		} else if _, err := os.Lstat(h.opts.socket); err == nil {
			h.log("hub control socket left in place (owned by another process): " + h.opts.socket)
		}
		close(h.done)
	})
}

func (h *hub) serve() {
	for {
		conn, err := h.listener.Accept()
		if err != nil {
			select {
			case <-h.done:
				return
			default:
				time.Sleep(20 * time.Millisecond)
				continue
			}
		}
		go h.handleConn(conn)
	}
}

func (h *hub) run() error {
	sockDir := filepath.Dir(h.opts.socket)
	if err := prepareSocketDir(sockDir); err != nil {
		return err
	}
	h.log("socket directory " + socketDirInfo(sockDir))
	h.log("bridge control socket path " + bridgeSocketPath(h.opts.socket))
	if raw, err := roundTrip(h.opts.socket, []byte(`{"id":"probe","cmd":"ping"}`), 300*time.Millisecond); err == nil {
		var probe struct {
			Kind string `json:"kind"`
		}
		if json.Unmarshal(raw, &probe) == nil && probe.Kind == "hub" {
			fmt.Println("Hub already running on", h.opts.socket)
			return nil
		}
	}
	if removed, err := removeStaleSocket(h.opts.socket, "hub"); err != nil {
		return err
	} else if removed {
		h.log("removed stale hub socket " + h.opts.socket)
	}
	ln, err := net.Listen("unix", h.opts.socket)
	if err != nil {
		return fmt.Errorf("listen unix %s: %w", h.opts.socket, err)
	}
	// The hub removes the socket file itself and only when it is still the
	// owner. Go's default unlink-on-close could delete another hub's socket.
	if ul, ok := ln.(*net.UnixListener); ok {
		ul.SetUnlinkOnClose(false)
	}
	if err := os.Chmod(h.opts.socket, 0o600); err != nil {
		_ = ln.Close()
		_ = os.Remove(h.opts.socket)
		return fmt.Errorf("set hub socket permissions %s: %w", h.opts.socket, err)
	}
	h.sockIdentity, _ = os.Lstat(h.opts.socket)
	h.listener = ln
	h.log("hub control socket ready " + h.opts.socket + " (mode 0600)")
	go h.serve()

	sig := make(chan os.Signal, 2)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() {
		select {
		case <-sig:
			h.log("signal received; shutting down")
			h.stop()
		case <-h.done:
		}
	}()

	h.tick()
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-h.done:
			return nil
		case <-ticker.C:
			h.tick()
		}
	}
}

func parseFlags() options {
	exe, _ := os.Executable()
	exeDir := filepath.Dir(exe)
	var opts options
	flag.StringVar(&opts.socket, "socket", defaultRuntimeSocket(), "control socket path")
	flag.StringVar(&opts.usbBin, "usb-bin", filepath.Join(exeDir, "enhanced-dualsense-usb"), "USB bridge binary")
	flag.StringVar(&opts.btBin, "bluetooth-bin", filepath.Join(exeDir, "enhanced-dualsense-bluetooth"), "Bluetooth bridge binary")
	flag.StringVar(&opts.configDir, "config-dir", defaultConfigDir(), "writable config directory")
	flag.StringVar(&opts.resDir, "resource-dir", defaultResourceDir(exeDir), "bundled resource directory")
	flag.BoolVar(&opts.daemon, "daemon", false, "detach and run in the background")
	flag.BoolVar(&opts.daemonChild, "daemon-child", false, "internal: run as the detached daemon process")
	flag.BoolVar(&opts.verbose, "verbose", false, "verbose logging")
	flag.BoolVar(&opts.status, "status", false, "print the JSON status of a running hub and exit")
	flag.Parse()
	opts.resDir = strings.TrimSpace(opts.resDir)
	return opts
}

func launchDaemon(opts options) error {
	logPath := defaultStateLogFile()
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		return err
	}
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer logFile.Close()
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	args := make([]string, 0, len(os.Args))
	args = append(args, "--daemon-child")
	for _, a := range os.Args[1:] {
		if a == "--daemon" || a == "--daemon-child" {
			continue
		}
		args = append(args, a)
	}
	// Keep the log path visible to status replies.
	_ = os.Setenv("EDS_HUB_LOG", logPath)
	cmd := exec.Command(exe, args...)
	cmd.Env = os.Environ()
	cmd.Stdin = nil
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if raw, err := roundTrip(opts.socket, []byte(`{"id":"probe","cmd":"ping"}`), 250*time.Millisecond); err == nil {
			var probe struct {
				Kind string `json:"kind"`
			}
			if json.Unmarshal(raw, &probe) == nil && probe.Kind == "hub" {
				return nil
			}
		}
		time.Sleep(120 * time.Millisecond)
	}
	return fmt.Errorf("hub did not answer on %s within 5s (log: %s)", opts.socket, logPath)
}

func main() {
	opts := parseFlags()
	if opts.status {
		raw, err := roundTrip(opts.socket, []byte(`{"id":"cli","cmd":"status"}`), 2*time.Second)
		if err != nil {
			fmt.Fprintln(os.Stderr, "enhanced-dualsense-hub: hub is not running on "+opts.socket+":", err)
			os.Exit(1)
		}
		var v any
		if err := json.Unmarshal(raw, &v); err != nil {
			fmt.Fprintln(os.Stderr, "enhanced-dualsense-hub: invalid reply from hub")
			os.Exit(1)
		}
		pretty, _ := json.MarshalIndent(v, "", "  ")
		fmt.Println(string(pretty))
		return
	}
	if opts.daemon && !opts.daemonChild {
		if err := launchDaemon(opts); err != nil {
			fmt.Fprintln(os.Stderr, "enhanced-dualsense-hub:", err)
			os.Exit(1)
		}
		return
	}
	opts.logFile = os.Getenv("EDS_HUB_LOG")
	h := newHub(opts)
	if err := h.run(); err != nil {
		fmt.Fprintln(os.Stderr, "enhanced-dualsense-hub:", err)
		os.Exit(1)
	}
}
