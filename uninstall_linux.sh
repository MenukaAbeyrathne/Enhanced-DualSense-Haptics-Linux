#!/usr/bin/env bash
# Removes the native Linux Enhanced PS5 DualSense Haptics Bridge.
# BeamNG mod files installed inside BeamNG are not touched.
set -euo pipefail

prefix="${EDS_PREFIX:-${XDG_DATA_HOME:-$HOME/.local/share}/enhanced-dualsense}"
bin_dir="${EDS_BIN_DIR:-$HOME/.local/bin}"
keep_config=0

usage() {
    cat <<'EOF'
Usage: ./uninstall_linux.sh [--prefix DIR] [--bin-dir DIR] [--keep-config]

  --prefix DIR   install directory (default: ~/.local/share/enhanced-dualsense)
  --bin-dir DIR  command wrapper directory (default: ~/.local/bin)
  --keep-config  keep Config/user_settings.json (and the rest of Config)
  --help         show this help
EOF
}

while [[ $# -gt 0 ]]; do
    case "$1" in
        --prefix) shift; prefix="$1" ;;
        --bin-dir) shift; bin_dir="$1" ;;
        --keep-config) keep_config=1 ;;
        -h|--help) usage; exit 0 ;;
        *) echo "Unknown option: $1" >&2; usage; exit 2 ;;
    esac
    shift
done

echo "==> Stopping running Bridge processes (if any)..."
pkill -f "$prefix/Bridge/enhanced-dualsense" 2>/dev/null || true

echo "==> Removing command wrappers..."
rm -f "$bin_dir/enhanced-dualsense" "$bin_dir/enhanced-dualsense-usb" "$bin_dir/enhanced-dualsense-bluetooth"

rules_dst="/etc/udev/rules.d/70-dualsense-bridge.rules"
if [[ -f "$rules_dst" ]]; then
    echo "==> Removing udev rule $rules_dst (sudo required)"
    sudo rm -f "$rules_dst"
    sudo udevadm control --reload-rules
    sudo udevadm trigger --subsystem-match=hidraw --subsystem-match=misc || true
fi

if [[ -d "$prefix" ]]; then
    if [[ "$keep_config" -eq 1 && -d "$prefix/Config" ]]; then
        echo "==> Removing Bridge files (keeping $prefix/Config)..."
        find "$prefix" -mindepth 1 -maxdepth 1 ! -name Config -exec rm -rf {} +
    else
        echo "==> Removing $prefix..."
        rm -rf "$prefix"
    fi
fi

echo "Uninstall complete. The BeamNG mod ZIP can be removed in BeamNG Mod Manager."
