#!/usr/bin/env bash
# Native Linux installer for Enhanced PS5 DualSense Haptics (Fedora / Nobara).
#
# What it does:
#   1. installs build/runtime packages with dnf (golang, gcc, alsa-lib, opus)
#   2. builds the USB (ALSA) and Bluetooth Bridge binaries
#   3. installs the Bridge, Config, launcher and a staged BeamNG mod ZIP under
#      ~/.local/share/enhanced-dualsense (override with EDS_PREFIX=...)
#   4. installs udev rules for DualSense hidraw and /dev/uinput (needs sudo)
#   5. adds enhanced-dualsense / -usb / -bluetooth commands to ~/.local/bin
#
# Re-run this script any time to update an existing installation.
set -euo pipefail

repo_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
prefix="${EDS_PREFIX:-${XDG_DATA_HOME:-$HOME/.local/share}/enhanced-dualsense}"
bin_dir="${EDS_BIN_DIR:-$HOME/.local/bin}"
skip_deps=0
skip_udev=0

usage() {
    cat <<'EOF'
Usage: ./install_linux.sh [--no-deps] [--no-udev] [--prefix DIR] [--bin-dir DIR]

  --no-deps     do not run dnf; use the tools already installed
  --no-udev     do not install /etc/udev/rules.d/70-dualsense-bridge.rules
  --prefix DIR  install directory (default: ~/.local/share/enhanced-dualsense)
  --bin-dir DIR command wrapper directory (default: ~/.local/bin)
  --help        show this help
EOF
}

while [[ $# -gt 0 ]]; do
    case "$1" in
        --no-deps) skip_deps=1 ;;
        --no-udev) skip_udev=1 ;;
        --prefix) shift; prefix="$1" ;;
        --bin-dir) shift; bin_dir="$1" ;;
        -h|--help) usage; exit 0 ;;
        *) echo "Unknown option: $1" >&2; usage; exit 2 ;;
    esac
    shift
done

if [[ "$(uname -s)" != "Linux" ]]; then
    echo "This installer is for Linux." >&2
    exit 1
fi

echo "==> Enhanced PS5 DualSense Haptics - Linux installer"
echo "    Repository: $repo_dir"
echo "    Prefix:     $prefix"

# ---- 1. dependencies -------------------------------------------------------
if [[ "$skip_deps" -eq 0 ]]; then
    if command -v dnf >/dev/null 2>&1; then
        missing=()
        command -v go >/dev/null 2>&1 || missing+=(golang)
        command -v gcc >/dev/null 2>&1 || missing+=(gcc)
        if command -v rpm >/dev/null 2>&1; then
            rpm -q alsa-lib >/dev/null 2>&1 || missing+=(alsa-lib)
            rpm -q opus >/dev/null 2>&1 || missing+=(opus)
        fi
        if [[ ${#missing[@]} -gt 0 ]]; then
            echo "==> Installing packages with dnf: ${missing[*]}"
            sudo dnf install -y "${missing[@]}"
        else
            echo "==> Required packages are already installed."
        fi
    else
        echo "!! dnf not found (not Fedora/Nobara?). Skipping dependency install."
        echo "   Make sure you have: go, gcc, libasound.so.2 (alsa-lib), libopus.so.0 (opus)."
    fi
fi

for tool in go gcc; do
    if ! command -v "$tool" >/dev/null 2>&1; then
        echo "error: '$tool' is required to build the Bridge." >&2
        exit 1
    fi
done

# ---- 2. build --------------------------------------------------------------
echo "==> Building Bridge binaries..."
mkdir -p "$prefix/Bridge" "$prefix/Config"
BRIDGE_OUT_DIR="$prefix/Bridge" bash "$repo_dir/Source/scripts/build_linux.sh"

# ---- 3. install files ------------------------------------------------------
echo "==> Installing Bridge files..."
cp -f "$repo_dir/Config/feel_profile_v1.json" "$prefix/Config/feel_profile_v1.json"
cp -f "$repo_dir/Linux/run-dualsense.sh" "$prefix/run-dualsense.sh"
chmod +x "$prefix/run-dualsense.sh"
[[ -f "$repo_dir/LICENSE" ]] && cp -f "$repo_dir/LICENSE" "$prefix/LICENSE"
[[ -f "$repo_dir/THIRD-PARTY-NOTICES.md" ]] && cp -f "$repo_dir/THIRD-PARTY-NOTICES.md" "$prefix/THIRD-PARTY-NOTICES.md"
[[ -f "$repo_dir/LINUX.md" ]] && cp -f "$repo_dir/LINUX.md" "$prefix/LINUX.md"

# Stage the BeamNG mod as a ZIP (same layout as the original mod ZIP).
mod_zip="$prefix/Enhanced_PS5_DualSense_Haptics_Linux_Mod.zip"
echo "==> Staging BeamNG mod ZIP..."
if command -v zip >/dev/null 2>&1; then
    rm -f "$mod_zip"
    (cd "$repo_dir/BeamNG-Mod" && zip -qr "$mod_zip" .)
elif command -v python3 >/dev/null 2>&1; then
    rm -f "$mod_zip"
    python3 - "$repo_dir/BeamNG-Mod" "$mod_zip" <<'PY'
import os, sys, zipfile
src, dst = sys.argv[1], sys.argv[2]
with zipfile.ZipFile(dst, "w", zipfile.ZIP_DEFLATED) as z:
    for base, _, files in os.walk(src):
        for name in files:
            full = os.path.join(base, name)
            z.write(full, os.path.relpath(full, src))
PY
else
    echo "!! Neither 'zip' nor 'python3' found; mod ZIP not staged."
    echo "   Zip the BeamNG-Mod folder contents yourself."
fi

# ---- 4. command wrappers ---------------------------------------------------
echo "==> Installing command wrappers in $bin_dir"
mkdir -p "$bin_dir"
write_wrapper() {
    local name="$1" mode="$2"
    cat > "$bin_dir/$name" <<EOF
#!/usr/bin/env bash
exec "$prefix/run-dualsense.sh" $mode "\$@"
EOF
    chmod +x "$bin_dir/$name"
}
write_wrapper "enhanced-dualsense" "auto"
write_wrapper "enhanced-dualsense-usb" "usb"
write_wrapper "enhanced-dualsense-bluetooth" "bluetooth"

case ":$PATH:" in
    *":$bin_dir:"*) ;;
    *) echo "!! $bin_dir is not in your PATH. Add it or call $prefix/run-dualsense.sh directly." ;;
esac

# ---- 5. udev rules ---------------------------------------------------------
if [[ "$skip_udev" -eq 0 ]]; then
    rules_src="$repo_dir/Linux/70-dualsense-bridge.rules"
    rules_dst="/etc/udev/rules.d/70-dualsense-bridge.rules"
    echo "==> Installing udev rules to $rules_dst (sudo required)"
    sudo install -m 0644 "$rules_src" "$rules_dst"
    sudo udevadm control --reload-rules
    sudo udevadm trigger --subsystem-match=hidraw --subsystem-match=misc || true
    echo "    If /dev/uinput is still not accessible after this, log out and back in."
else
    echo "==> Skipping udev rules (--no-udev)."
fi

# ---- 6. done ---------------------------------------------------------------
cat <<EOF

Installation complete.

Next steps:
  1. BeamNG mod: install this ZIP through BeamNG Mod Manager (or copy it to your BeamNG mods folder):
       $mod_zip
  2. In BeamNG: disable the native controller vibration.
  3. In Steam: for BeamNG.drive open Properties > Controller and set 'Disable Steam Input'
     (Steam Input must not manage the DualSense while the Bridge talks to it).
  4. KDE Plasma audio: System Settings > Sound > Configure (DualSense) > Profile: 'Pro Audio'
     The Bridge also tries to set this profile automatically with pactl.
  5. Connect the DualSense (USB first), then run:
       enhanced-dualsense
     or:
       enhanced-dualsense-usb --diagnostic-status
       enhanced-dualsense-bluetooth --diagnostic-status

Configuration files live in: $prefix/Config
See $prefix/LINUX.md for setup, troubleshooting and removal.
EOF
