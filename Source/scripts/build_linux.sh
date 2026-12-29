#!/usr/bin/env bash
# Build the native Linux Bridge binaries (USB/ALSA and Bluetooth).
# Requires: go (1.23+), gcc (cgo). Runtime libraries: libasound.so.2, libopus.so.0.
set -euo pipefail

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
source_dir="$(cd -- "$script_dir/.." && pwd)"
repo_dir="$(cd -- "$source_dir/.." && pwd)"
out_dir="${BRIDGE_OUT_DIR:-$repo_dir/Bridge}"

if ! command -v go >/dev/null 2>&1; then
    echo "error: Go is not installed. On Fedora/Nobara run: sudo dnf install golang gcc alsa-lib opus" >&2
    exit 1
fi
if ! command -v gcc >/dev/null 2>&1; then
    echo "error: gcc is not installed (needed for cgo). Run: sudo dnf install gcc" >&2
    exit 1
fi

mkdir -p "$out_dir"
cd "$source_dir"

export CGO_ENABLED=1
ldflags="-s -w"

echo "Building USB (ALSA haptics) bridge..."
go build -trimpath -buildvcs=false -ldflags "$ldflags" -tags usb -o "$out_dir/enhanced-dualsense-usb" .

echo "Building Bluetooth bridge..."
go build -trimpath -buildvcs=false -ldflags "$ldflags" -tags bluetooth -o "$out_dir/enhanced-dualsense-bluetooth" .

echo "Building supervisor hub..."
CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags "$ldflags" -o "$out_dir/enhanced-dualsense-hub" ./hub

echo "Built Linux binaries in $out_dir:"
ls -l "$out_dir/enhanced-dualsense-usb" "$out_dir/enhanced-dualsense-bluetooth" "$out_dir/enhanced-dualsense-hub"
