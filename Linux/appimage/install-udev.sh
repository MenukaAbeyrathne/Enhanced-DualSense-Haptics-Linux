#!/usr/bin/env bash
# Install DualSense / uinput udev permissions for Enhanced DualSense Haptics.
# Run as root:  pkexec /usr/bin/bash install-udev.sh [DESTINATION]
# The GUI copies this script and the rule file into a small temporary folder
# and calls pkexec with a clean environment.
set -euo pipefail

if [[ "${EUID:-$(id -u)}" -ne 0 ]]; then
    echo "This script must run as root (pkexec /usr/bin/bash install-udev.sh)." >&2
    exit 1
fi

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
rules_src=""
for candidate in \
    "$script_dir/70-dualsense-bridge.rules" \
    "$script_dir/../70-dualsense-bridge.rules" \
    "${EDS_APPDIR:-}/usr/share/enhanced-dualsense/scripts/70-dualsense-bridge.rules"; do
    if [[ -n "$candidate" && -f "$candidate" ]]; then
        rules_src="$candidate"
        break
    fi
done
if [[ -z "$rules_src" ]]; then
    echo "70-dualsense-bridge.rules not found next to this script." >&2
    exit 1
fi

rules_dst="${1:-/etc/udev/rules.d/70-dualsense-bridge.rules}"
if [[ "$rules_dst" != /* || "$rules_dst" == *".."* ]]; then
    echo "Invalid rule destination: $rules_dst" >&2
    exit 1
fi

rules_dir="$(dirname -- "$rules_dst")"
if ! mkdir -p "$rules_dir"; then
    echo "Cannot create $rules_dir" >&2
    exit 3
fi
if ! tmp="$(mktemp "$rules_dir/.70-dualsense-bridge.rules.XXXXXX")"; then
    echo "Cannot write into $rules_dir" >&2
    exit 3
fi
if ! install -m 0644 "$rules_src" "$tmp" || ! mv -f "$tmp" "$rules_dst"; then
    rm -f "$tmp"
    echo "Cannot install $rules_dst" >&2
    exit 3
fi
if ! cmp -s "$rules_src" "$rules_dst"; then
    echo "Installed rule file does not match the bundled rule: $rules_dst" >&2
    exit 3
fi
echo "Installed $rules_dst"

if command -v udevadm >/dev/null 2>&1; then
    udevadm control --reload-rules 2>/dev/null || true
    udevadm trigger --subsystem-match=hidraw --subsystem-match=misc 2>/dev/null || true
fi
echo "Done. Reconnect the controller. If /dev/uinput is still not accessible, log out and back in."
