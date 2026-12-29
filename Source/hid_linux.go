//go:build linux && (usb || bluetooth)

package main

// Native Linux DualSense HID transport.
//
// This file replaces the Windows SetupAPI / hid.dll / kernel32 transport from
// hid_windows.go and usb_hid_windows.go. It talks to the kernel hidraw driver
// directly:
//   - enumeration reads /sys/class/hidraw/*/device/uevent
//   - output reports use write() on /dev/hidrawN
//   - input reports use read() on a separate read-only file descriptor
//   - feature reports use the HIDIOCGFEATURE ioctl
//
// The DualSense is handled by the in-kernel hid-playstation driver; hidraw
// coexists with it (this is the same mechanism dualsensectl uses).

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

const (
	dualSenseCalibrationFeatureSize = 41

	sonyVID          = 0x054C
	dualSensePID     = 0x0CE6
	dualSenseEdgePID = 0x0DF2

	hidrawBusUSB       = "0003"
	hidrawBusBluetooth = "0005"

	usbInputReportLen  = 64
	usbOutputReportLen = 48
	btInputReportLen   = 78
	btOutputReportLen  = 78
)

type device struct {
	fd          int
	mu          sync.Mutex
	path        string
	product     string
	serial      string // Bluetooth MAC address when known
	transport   string // "USB" or "Bluetooth"
	productID   uint16
	outputLen   int
	inputLen    int
	featureLen  int
	writeLogged bool
}

func hidFeatureReportLength(featureLen int) int {
	if featureLen <= 0 {
		return 64
	}
	return featureLen
}

// hidIOC builds a Linux _IOC request number for the HID ioctl family ('H').
func hidIOC(dir, nr, size uintptr) uintptr {
	return (dir << 30) | ((size & 0x3fff) << 16) | ('H' << 8) | (nr & 0xff)
}

// HIDIOCGFEATURE(len) = _IOC(_IOC_READ|_IOC_WRITE, 'H', 0x07, len)
func hidIOCGetFeature(len int) uintptr {
	return hidIOC(3, 0x07, uintptr(len))
}

type hidrawEntry struct {
	path      string
	name      string
	serial    string
	transport string
	productID uint16
}

func parseHIDUevent(data []byte) (vid, pid int, bus, name, uniq string, ok bool) {
	for _, line := range strings.Split(string(data), "\n") {
		key, value, found := strings.Cut(strings.TrimSpace(line), "=")
		if !found {
			continue
		}
		switch key {
		case "HID_ID":
			// BUS:VID:PID, all hexadecimal with fixed widths.
			parts := strings.Split(value, ":")
			if len(parts) != 3 {
				continue
			}
			bus = strings.ToLower(parts[0])
			v, err1 := strconv.ParseInt(parts[1], 16, 32)
			p, err2 := strconv.ParseInt(parts[2], 16, 32)
			if err1 == nil && err2 == nil {
				vid, pid = int(v), int(p)
				ok = true
			}
		case "HID_NAME":
			name = value
		case "HID_UNIQ":
			uniq = strings.TrimSpace(value)
		}
	}
	return
}

func listHIDRawDualSense() []hidrawEntry {
	entries, err := os.ReadDir("/sys/class/hidraw")
	if err != nil {
		return nil
	}
	var out []hidrawEntry
	for _, entry := range entries {
		node := entry.Name()
		if !strings.HasPrefix(node, "hidraw") {
			continue
		}
		uevent, err := os.ReadFile(filepath.Join("/sys/class/hidraw", node, "device", "uevent"))
		if err != nil {
			continue
		}
		vid, pid, bus, name, uniq, ok := parseHIDUevent(uevent)
		if !ok || vid != sonyVID || (pid != dualSensePID && pid != dualSenseEdgePID) {
			continue
		}
		transport := ""
		switch bus {
		case hidrawBusUSB:
			transport = "USB"
		case hidrawBusBluetooth:
			transport = "Bluetooth"
		default:
			continue
		}
		if strings.TrimSpace(name) == "" {
			name = "DualSense"
		}
		out = append(out, hidrawEntry{
			path:      filepath.Join("/dev", node),
			name:      name,
			serial:    uniq,
			transport: transport,
			productID: uint16(pid),
		})
	}
	return out
}

func enumerateHIDDualSense(transport string) ([]*device, error) {
	var out []*device
	for _, entry := range listHIDRawDualSense() {
		if entry.transport != transport {
			continue
		}
		fd, err := syscall.Open(entry.path, syscall.O_RDWR|syscall.O_CLOEXEC, 0)
		if err != nil {
			continue
		}
		d := &device{
			fd:         fd,
			path:       entry.path,
			product:    entry.name,
			serial:     entry.serial,
			transport:  entry.transport,
			productID:  entry.productID,
			featureLen: 64,
		}
		if transport == "USB" {
			d.inputLen = usbInputReportLen
			d.outputLen = usbOutputReportLen
		} else {
			d.inputLen = btInputReportLen
			d.outputLen = btOutputReportLen
		}
		out = append(out, d)
	}
	return out, nil
}

func findUSBDualSense() (*device, error) {
	ds, err := enumerateHIDDualSense("USB")
	if err != nil {
		return nil, err
	}
	if len(ds) == 0 {
		return nil, nil
	}
	d := ds[0]
	for _, other := range ds[1:] {
		other.close()
	}
	return d, nil
}

func findBluetoothDualSense() (*device, error) {
	ds, err := enumerateHIDDualSense("Bluetooth")
	if err != nil {
		return nil, err
	}
	if len(ds) == 0 {
		return nil, nil
	}
	d := ds[0]
	for _, other := range ds[1:] {
		other.close()
	}
	return d, nil
}

func (d *device) close() {
	if d == nil {
		return
	}
	d.mu.Lock()
	if d.fd >= 0 {
		_ = syscall.Close(d.fd)
		d.fd = -1
	}
	d.mu.Unlock()
}

func writeAllFD(fd int, data []byte) error {
	for len(data) > 0 {
		n, err := syscall.Write(fd, data)
		if err == syscall.EINTR {
			continue
		}
		if err == syscall.EAGAIN {
			// hidraw output can briefly report EAGAIN when the transport queue is
			// full. Wait for the next report slot instead of dropping the report.
			syscall.Select(fd+1, nil, nil, nil, &syscall.Timeval{Usec: 500})
			continue
		}
		if err != nil {
			return err
		}
		if n <= 0 {
			return fmt.Errorf("HID write returned %d bytes", n)
		}
		data = data[n:]
	}
	return nil
}

func (d *device) writeReport(report []byte) error {
	if d == nil {
		return fmt.Errorf("controller is closed")
	}
	if len(report) == 0 {
		return fmt.Errorf("empty HID report")
	}
	wire := report
	if d.outputLen > len(report) && d.transport == "USB" {
		wire = make([]byte, d.outputLen)
		copy(wire, report)
		if !d.writeLogged && runtimeDiagnosticsEnabled() {
			fmt.Printf("Linux HID route: logical %d-byte report padded to %d bytes.\n", len(report), len(wire))
			d.writeLogged = true
		}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.fd < 0 {
		return fmt.Errorf("controller is closed")
	}
	return writeAllFD(d.fd, wire)
}

func (d *device) writeReportExact(report []byte) error {
	if d == nil {
		return fmt.Errorf("controller is closed")
	}
	if len(report) == 0 {
		return fmt.Errorf("empty HID report")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.fd < 0 {
		return fmt.Errorf("controller is closed")
	}
	return writeAllFD(d.fd, report)
}

func (d *device) readReportOnce() ([]byte, error) {
	if d == nil {
		return nil, fmt.Errorf("controller is closed")
	}
	if d.inputLen <= 0 {
		return nil, fmt.Errorf("invalid HID input report size: %d", d.inputLen)
	}
	fd := d.fd
	if fd < 0 {
		return nil, fmt.Errorf("controller is closed")
	}
	buf := make([]byte, d.inputLen)
	for {
		n, err := syscall.Read(fd, buf)
		if err == syscall.EINTR {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("hidraw read: %w", err)
		}
		if n == 0 {
			return nil, fmt.Errorf("hidraw read returned an empty report")
		}
		return buf[:n], nil
	}
}

// getFeature requests a numbered HID feature report through HIDIOCGFEATURE.
func (d *device) getFeature(reportID byte, length int) ([]byte, error) {
	if d == nil || d.fd < 0 {
		return nil, fmt.Errorf("controller is closed")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	fd := d.fd
	if fd < 0 {
		return nil, fmt.Errorf("controller is closed")
	}
	return featureReportFD(fd, reportID, length)
}

func featureReportFD(fd int, reportID byte, length int) ([]byte, error) {
	if length < 1 {
		return nil, fmt.Errorf("invalid feature report length %d", length)
	}
	buf := make([]byte, length)
	buf[0] = reportID
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), hidIOCGetFeature(length), uintptr(unsafe.Pointer(&buf[0])))
	if errno != 0 {
		return nil, fmt.Errorf("HIDIOCGFEATURE(0x%02X, %d bytes): %w", reportID, length, errno)
	}
	return buf, nil
}

// openHIDReadOnly opens an independent read-only descriptor for the extended
// input stream. It mirrors the Windows second-handle design: the writer and the
// input reader never share a descriptor.
func openHIDReadOnly(path string) (int, error) {
	return syscall.Open(path, syscall.O_RDONLY|syscall.O_CLOEXEC, 0)
}

func closeHIDFD(fd int) {
	if fd >= 0 {
		_ = syscall.Close(fd)
	}
}

func readHIDReportFD(fd int, buf []byte) (int, error) {
	for {
		n, err := syscall.Read(fd, buf)
		if err == syscall.EINTR {
			continue
		}
		if err != nil {
			return 0, err
		}
		return n, nil
	}
}

// ---- feature-report helpers shared with the neutral diagnostics ----

func hidFeatureLenForDevice(d *device) int {
	if d == nil {
		return 0
	}
	return hidFeatureReportLength(d.featureLen)
}

// readDualSenseMotionCalibrationFD reads Sony calibration feature report 0x05
// and parses it with the original shared parser. Linux hid-playstation defines
// this report as 41 bytes; a few firmwares answer 64-byte requests, so fall
// back to that size like the original Windows code path does.
func readDualSenseMotionCalibrationFD(fd int) (dualSenseMotionCalibration, []byte, error) {
	raw, err := readDualSenseMotionCalibrationFeatureFD(fd)
	if err != nil {
		return dualSenseMotionCalibration{}, nil, err
	}
	cal, err := parseDualSenseMotionCalibration(raw)
	return cal, raw, err
}

func readDualSenseMotionCalibrationFeatureFD(fd int) ([]byte, error) {
	var lastErr error
	for _, length := range []int{dualSenseCalibrationFeatureSize, 64} {
		buf, err := featureReportFD(fd, 0x05, length)
		if err == nil && len(buf) >= 35 && buf[0] == 0x05 {
			return buf, nil
		}
		if err != nil {
			lastErr = err
		} else {
			lastErr = fmt.Errorf("invalid calibration feature report")
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("DualSense calibration feature 0x05 unavailable")
	}
	return nil, lastErr
}

func readDualSenseMotionCalibrationForDevice(d *device) (dualSenseMotionCalibration, error) {
	if d == nil || d.fd < 0 {
		return dualSenseMotionCalibration{}, fmt.Errorf("invalid HID handle")
	}
	raw, err := d.getFeature(0x05, dualSenseCalibrationFeatureSize)
	if err != nil {
		return dualSenseMotionCalibration{}, err
	}
	return parseDualSenseMotionCalibration(raw)
}

func readDualSenseMotionCalibrationFeatureForDevice(d *device) ([]byte, error) {
	if d == nil || d.fd < 0 {
		return nil, fmt.Errorf("invalid HID handle")
	}
	return d.getFeature(0x05, dualSenseCalibrationFeatureSize)
}

// enableRealtimeScheduling raises this process' nice value modestly so BeamNG
// rendering does not starve the ~10.67 ms haptic cadence. Failure (no
// CAP_SYS_NICE, common for normal users) is harmless and ignored.
func enableRealtimeScheduling() func() {
	_ = syscall.Setpriority(syscall.PRIO_PROCESS, 0, -5)
	return func() {}
}
