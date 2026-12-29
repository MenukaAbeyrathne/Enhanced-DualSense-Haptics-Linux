//go:build linux && bluetooth

package main

// Linux replacement for bluetooth_radio_disconnect_windows.go.
// BlueZ is asked to disconnect the controller through bluetoothctl. If
// bluetoothctl is unavailable the idle power-off is reported as an error and
// the Bridge keeps waiting (it never fakes a disconnect).

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

func readDualSenseBluetoothAddressLinux(d *device) (uint64, error) {
	if d == nil {
		return 0, fmt.Errorf("controller is closed")
	}
	// Report 0x09 is the pairing feature report. Linux hid-playstation defines
	// it as 20 bytes; some stacks answer 21 or 64.
	var lastErr error
	for _, length := range []int{20, 21, 64} {
		buf, err := d.getFeature(dualSensePairingFeatureID, length)
		if err != nil {
			lastErr = err
			continue
		}
		if addr, err := parseDualSensePairingBluetoothAddress(buf); err == nil {
			return addr, nil
		} else {
			lastErr = err
		}
	}
	// hid-playstation/sysfs expose the Bluetooth address as HID_UNIQ; the
	// Bluetooth enumeration already stored it in d.serial.
	if addr, err := parseBluetoothAddressString(d.serial); err == nil {
		if runtimeDiagnosticsEnabled() {
			fmt.Printf("Bluetooth power-off: controller address from HID serial %s.\n", formatBluetoothAddress(addr))
		}
		return addr, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("DualSense pairing feature 0x09 unavailable")
	}
	return 0, lastErr
}

func disconnectDualSenseBluetoothViaLinux(d *device) error {
	addr, err := readDualSenseBluetoothAddressLinux(d)
	if err != nil {
		return err
	}
	mac := formatBluetoothAddress(addr)
	if runtimeDiagnosticsEnabled() {
		fmt.Printf("Bluetooth power-off: BlueZ disconnect for DualSense %s.\n", mac)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "bluetoothctl", "disconnect", mac).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return fmt.Errorf("bluetoothctl disconnect %s: %w (%s)", mac, err, msg)
		}
		return fmt.Errorf("bluetoothctl disconnect %s: %w", mac, err)
	}
	return nil
}
