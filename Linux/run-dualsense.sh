#!/usr/bin/env bash
# Launcher for the native Linux Enhanced PS5 DualSense Haptics Bridge.
#
# Usage:
#   run-dualsense.sh [auto|usb|bluetooth] [bridge options...]
#
# auto: detect USB first, then Bluetooth, and keep scanning after a controller
# disconnect or a hot-plug. Any other options are passed to the Bridge binary
# (for example: run-dualsense.sh auto --diagnostic-status).
set -uo pipefail

install_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
bridge_dir="$install_dir/Bridge"
usb_bin="$bridge_dir/enhanced-dualsense-usb"
bt_bin="$bridge_dir/enhanced-dualsense-bluetooth"

mode="auto"
if [[ $# -gt 0 ]]; then
    case "$1" in
        auto|usb|bluetooth|bt)
            mode="$1"
            shift
            ;;
    esac
fi
if [[ "$mode" == "bt" ]]; then
    mode="bluetooth"
fi

if [[ ! -x "$usb_bin" || ! -x "$bt_bin" ]]; then
    echo "Bridge binaries not found in $bridge_dir. Run install_linux.sh first." >&2
    exit 1
fi

has_usb() { "$usb_bin" --probe >/dev/null 2>&1; }
has_bt() { "$bt_bin" --probe >/dev/null 2>&1; }

run_bridge() {
    local rc=0
    case "$mode" in
        usb)
            "$usb_bin" --launcher-auto "$@" || rc=$?
            ;;
        bluetooth)
            "$bt_bin" --launcher-auto "$@" || rc=$?
            ;;
        auto)
            if has_usb; then
                "$usb_bin" --launcher-auto "$@" || rc=$?
            elif has_bt; then
                "$bt_bin" --launcher-auto "$@" || rc=$?
            else
                rc=1
            fi
            ;;
    esac
    return "$rc"
}

if [[ "$mode" != "auto" ]]; then
    # Explicit transport: still retry after hot-plug/disconnect (exit 1/2/3/10/11).
    while true; do
        run_bridge "$@"
        rc=$?
        case "$rc" in
            0|130|143|4) exit "$rc" ;;
            *)
                echo "Bridge stopped (code $rc). Rescanning for the controller..."
                sleep 1
                ;;
        esac
    done
fi

waiting_printed=0
while true; do
    if has_usb || has_bt; then
        waiting_printed=0
        run_bridge "$@"
        rc=$?
        case "$rc" in
            0|130|143|4)
                exit "$rc"
                ;;
            *)
                echo "Bridge stopped (code $rc). Rescanning for the controller..."
                sleep 1
                ;;
        esac
    else
        if [[ "$waiting_printed" -eq 0 ]]; then
            echo "Waiting for a DualSense controller over USB or Bluetooth..."
            waiting_printed=1
        fi
        sleep 1
    fi
done
