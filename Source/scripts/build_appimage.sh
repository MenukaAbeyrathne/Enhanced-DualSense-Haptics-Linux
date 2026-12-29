#!/usr/bin/env bash
# Build Enhanced-DualSense-Linux-x86_64.AppImage
#
# One self-contained AppImage with:
#   - the Go haptic supervisor (hub) and the USB + Bluetooth bridge binaries
#   - the Qt 6 / QML graphical interface (with the needed Qt libraries, plugins
#     and QML modules, but no kernel drivers or GPU/audio system libraries)
#   - the original BeamNG Lua mod zip, udev helper, icon and desktop entry
#
# Requirements on the build machine:
#   go 1.23+, gcc, make, zip, Qt 6.7+ for linux_gcc_64 (QT_PREFIX),
#   appimagetool + AppImage type2 runtime, a dir with mksquashfs in PATH
#   (MKSQUASHFS_DIR), patchelf (optional, removes the build rpath),
#   and the system libraries the Qt build links against (LIBS_DIRS).
#
# Environment overrides:
#   QT_PREFIX        Qt gcc_64 prefix           (default: ~/Qt/6.7.2/gcc_64)
#   OUT              output AppImage path
#   APPIMAGETOOL     appimagetool binary
#   RUNTIME_FILE     AppImage type2 runtime
#   MKSQUASHFS_DIR   directory that contains mksquashfs
#   PATCHELF         patchelf binary (optional)
#   LIBS_DIRS        colon-separated dirs with non-Qt dependency libraries
#   OPUS_LIB         libopus.so.0 to bundle for the Bluetooth speaker (optional)
#   SKIP_GUI_BUILD=1 reuse Linux/gui/build/enhanced-dualsense-gui
set -euo pipefail

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
source_dir="$(cd -- "$script_dir/.." && pwd)"
repo_dir="$(cd -- "$source_dir/.." && pwd)"
gui_dir="$repo_dir/Linux/gui"

QT_PREFIX="${QT_PREFIX:-$HOME/Qt/6.7.2/gcc_64}"
OUT="${OUT:-$repo_dir/Enhanced-DualSense-Linux-x86_64.AppImage}"
APPIMAGETOOL="${APPIMAGETOOL:-/tmp/appimgtools/squashfs-root/AppRun}"
RUNTIME_FILE="${RUNTIME_FILE:-/tmp/appimgtools/type2-runtime}"
MKSQUASHFS_DIR="${MKSQUASHFS_DIR:-/tmp/appimgtools/sq/usr/bin}"
PATCHELF="${PATCHELF:-/tmp/appimgtools/pe/usr/bin/patchelf}"
LIBS_DIRS="${LIBS_DIRS:-/tmp/qtlibs}"
OPUS_LIB="${OPUS_LIB:-/tmp/rtlibs/root/usr/lib/x86_64-linux-gnu/libopus.so.0}"
APPDIR="$source_dir/dist/Enhanced-DualSense.AppDir"
VERSION="1.0.2"

for tool in go gcc make zip; do
    command -v "$tool" >/dev/null 2>&1 || { echo "error: '$tool' is required" >&2; exit 1; }
done
[[ -d "$QT_PREFIX" ]] || { echo "error: QT_PREFIX not found: $QT_PREFIX" >&2; exit 1; }
[[ -x "$APPIMAGETOOL" ]] || { echo "error: appimagetool not found: $APPIMAGETOOL" >&2; exit 1; }
[[ -f "$RUNTIME_FILE" ]] || { echo "error: AppImage runtime not found: $RUNTIME_FILE" >&2; exit 1; }
export PATH="$MKSQUASHFS_DIR:$PATH"
command -v mksquashfs >/dev/null 2>&1 || { echo "error: mksquashfs not found (MKSQUASHFS_DIR=$MKSQUASHFS_DIR)" >&2; exit 1; }

echo "==> Preparing AppDir: $APPDIR"
rm -rf "$APPDIR"
mkdir -p "$APPDIR/usr/bin" "$APPDIR/usr/lib" "$APPDIR/usr/plugins" "$APPDIR/usr/qml" \
         "$APPDIR/usr/share/applications" "$APPDIR/usr/share/icons/hicolor/512x512/apps" \
         "$APPDIR/usr/share/enhanced-dualsense/scripts" "$APPDIR/usr/share/enhanced-dualsense/Config"

# ---- 1. Go backend ---------------------------------------------------------
echo "==> Building Go backend (USB bridge, Bluetooth bridge, hub)..."
(
    cd "$source_dir"
    CGO_ENABLED=1 go build -trimpath -buildvcs=false -ldflags "-s -w" -tags usb -o "$APPDIR/usr/bin/enhanced-dualsense-usb" .
    CGO_ENABLED=1 go build -trimpath -buildvcs=false -ldflags "-s -w" -tags bluetooth -o "$APPDIR/usr/bin/enhanced-dualsense-bluetooth" .
    CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags "-s -w" -o "$APPDIR/usr/bin/enhanced-dualsense-hub" ./hub
)

# ---- 2. Qt 6 / QML GUI -----------------------------------------------------
echo "==> Building Qt 6 / QML GUI..."
if [[ "${SKIP_GUI_BUILD:-0}" != "1" ]]; then
    mkdir -p "$gui_dir/build"
    (
        cd "$gui_dir/build"
        "$QT_PREFIX/bin/qmake" ../eds_gui.pro >/dev/null
        make -j"$(nproc)" >/dev/null
    )
fi
[[ -x "$gui_dir/build/enhanced-dualsense-gui" ]] || { echo "error: GUI binary missing; build it first" >&2; exit 1; }
cp -f "$gui_dir/build/enhanced-dualsense-gui" "$APPDIR/usr/bin/enhanced-dualsense-gui"
if [[ -x "$PATCHELF" ]]; then
    "$PATCHELF" --remove-rpath "$APPDIR/usr/bin/enhanced-dualsense-gui" 2>/dev/null || true
fi

# ---- 3. Icon, desktop entry, resources -------------------------------------
echo "==> Installing resources..."
icon="$gui_dir/icons/enhanced-dualsense.png"
if [[ ! -f "$icon" ]]; then
    echo "error: icon missing: $icon (generate it with Linux/gui/tools/make_icon.cpp)" >&2
    exit 1
fi
cp -f "$icon" "$APPDIR/enhanced-dualsense.png"
cp -f "$icon" "$APPDIR/usr/share/icons/hicolor/512x512/apps/enhanced-dualsense.png"
cp -f "$repo_dir/Linux/appimage/enhanced-dualsense.desktop" "$APPDIR/enhanced-dualsense.desktop"
cp -f "$repo_dir/Linux/appimage/enhanced-dualsense.desktop" "$APPDIR/usr/share/applications/enhanced-dualsense.desktop"
cp -f "$repo_dir/Linux/appimage/AppRun" "$APPDIR/AppRun"
chmod 755 "$APPDIR/AppRun"
cp -f "$repo_dir/Linux/appimage/install-udev.sh" "$APPDIR/usr/share/enhanced-dualsense/scripts/install-udev.sh"
chmod 755 "$APPDIR/usr/share/enhanced-dualsense/scripts/install-udev.sh"
cp -f "$repo_dir/Linux/70-dualsense-bridge.rules" "$APPDIR/usr/share/enhanced-dualsense/scripts/70-dualsense-bridge.rules"
cp -f "$repo_dir/Config/feel_profile_v1.json" "$APPDIR/usr/share/enhanced-dualsense/Config/feel_profile_v1.json"
for doc in LICENSE THIRD-PARTY-NOTICES.md LINUX.md; do
    [[ -f "$repo_dir/$doc" ]] && cp -f "$repo_dir/$doc" "$APPDIR/usr/share/enhanced-dualsense/$doc"
done
echo "$VERSION" > "$APPDIR/usr/share/enhanced-dualsense/VERSION"

# Original BeamNG mod, zipped from the untouched BeamNG-Mod folder.
mod_zip="$APPDIR/usr/share/enhanced-dualsense/Enhanced_PS5_DualSense_Haptics_BeamNG_Mod.zip"
(cd "$repo_dir/BeamNG-Mod" && zip -qr "$mod_zip" .)

cat > "$APPDIR/usr/bin/qt.conf" <<'EOF'
[Paths]
Prefix = ..
Plugins = plugins
QmlImports = qml
EOF

# ---- 4. Qt libraries, plugins and QML modules ------------------------------
echo "==> Bundling Qt runtime..."
QT_LIB="$QT_PREFIX/lib"
for name in Core Gui Qml QmlModels QmlWorkerScript Quick QuickControls2 QuickControls2Basic \
            QuickControls2BasicStyleImpl QuickControls2Impl QuickTemplates2 QuickLayouts OpenGL \
            Network DBus XcbQpa WaylandClient WaylandEglClientHwIntegration WlShellIntegration; do
    for f in "$QT_LIB/libQt6$name.so.6" "$QT_LIB/libQt6$name.so.6.7.2"; do
        [[ -f "$f" ]] && cp -L "$f" "$APPDIR/usr/lib/"
    done
done
for f in "$QT_LIB"/libicu*.so.73*; do
    [[ -f "$f" ]] && cp -L "$f" "$APPDIR/usr/lib/"
done

mkdir -p "$APPDIR/usr/plugins/platforms" "$APPDIR/usr/plugins/imageformats" "$APPDIR/usr/plugins/platforminputcontexts" \
         "$APPDIR/usr/plugins/platformthemes" "$APPDIR/usr/plugins/xcbglintegrations" \
         "$APPDIR/usr/plugins/wayland-decoration-client" "$APPDIR/usr/plugins/wayland-graphics-integration-client" \
         "$APPDIR/usr/plugins/wayland-shell-integration"
for f in libqxcb.so libqoffscreen.so libqminimal.so libqwayland-generic.so libqwayland-egl.so; do
    cp -L "$QT_PREFIX/plugins/platforms/$f" "$APPDIR/usr/plugins/platforms/"
done
cp -L "$QT_PREFIX"/plugins/imageformats/*.so "$APPDIR/usr/plugins/imageformats/"
cp -L "$QT_PREFIX"/plugins/platforminputcontexts/*.so "$APPDIR/usr/plugins/platforminputcontexts/"
cp -L "$QT_PREFIX"/plugins/platformthemes/libqxdgdesktopportal.so "$APPDIR/usr/plugins/platformthemes/" 2>/dev/null || true
cp -L "$QT_PREFIX"/plugins/xcbglintegrations/*.so "$APPDIR/usr/plugins/xcbglintegrations/"
cp -L "$QT_PREFIX"/plugins/wayland-decoration-client/*.so "$APPDIR/usr/plugins/wayland-decoration-client/"
cp -L "$QT_PREFIX"/plugins/wayland-graphics-integration-client/*.so "$APPDIR/usr/plugins/wayland-graphics-integration-client/"
cp -L "$QT_PREFIX"/plugins/wayland-shell-integration/*.so "$APPDIR/usr/plugins/wayland-shell-integration/"

cp -a "$QT_PREFIX/qml/QtQuick" "$APPDIR/usr/qml/"
cp -a "$QT_PREFIX/qml/QtQml" "$APPDIR/usr/qml/"
# Trim modules this application does not use.
rm -rf "$APPDIR/usr/qml/QtQuick/Particles" "$APPDIR/usr/qml/QtQuick/Shapes" "$APPDIR/usr/qml/QtQuick/Effects" \
       "$APPDIR/usr/qml/QtQuick/LocalStorage" "$APPDIR/usr/qml/QtQuick/NativeStyle" "$APPDIR/usr/qml/QtQuick/tooling" \
       "$APPDIR/usr/qml/QtQml/XmlListModel" "$APPDIR/usr/qml/QtQuick/Controls"/*/libqtquickcontrols2*test* 2>/dev/null || true

# Non-Qt dependency libraries: copy the ldd closure of everything in the AppDir,
# but never bundle libraries that must come from the host desktop / system:
#
#   glibc, libstdc++, libgcc                      ABI base of the host
#   libGL*, libEGL*, libGLX*, libOpenGL, libdrm*, libgbm*, libglapi, libvulkan*,
#   libLLVM*, libgallium*                         GPU / Mesa stack (uses the
#                                                 desktop's drivers and window system)
#   libwayland-*, libxkbcommon*, libxcb*, libX11*, Xau/Xdmcp/ICE/SM/Xext
#                                                 window system libraries. Bundling
#                                                 older copies breaks the host's
#                                                 Mesa EGL/GLX and the user's input.
#   libglib-2.0, libgthread-2.0, libgobject-2.0, libgio-2.0, libgmodule-2.0,
#   libpcre2*, libpcre, libffi, libdbus-1, libsystemd, libcap, libgcrypt,
#   libgpg-error, libbsd, libmd                      base desktop libraries that
#                                                 host tools (pkexec/polkit) also
#                                                 use. On every Nobara/Fedora KDE
#                                                 system they are installed.
#   libasound                                     ALSA, talks to PipeWire/PulseAudio
#
# Qt libraries, Qt plugins/QML, ICU (specific soname), fontconfig/freetype,
# libpng, brotli, zlib family and libopus stay bundled (libopus is dlopen()ed by
# the Bluetooth bridge for the controller speaker).
BLOCK_RE='^(linux-vdso|ld-linux.*|libc|libm|libdl|libpthread|librt|libresolv|libutil|libnsl|libanl|libmvec|libthread_db|libstdc\+\+|libgcc_s|libGL|libGLU|libEGL|libGLX|libGLdispatch|libOpenGL|libdrm|libdrm_.*|libgbm|libglapi|libvulkan|libLLVM.*|libgallium.*|libasound|libwayland-.*|libxkbcommon.*|libxcb.*|libX11.*|libXau|libXdmcp|libICE|libSM|libXext|libXxf86vm|libglib-2\.0|libgthread-2\.0|libgobject-2\.0|libgio-2\.0|libgmodule-2\.0|libpcre2?.*|libffi|libdbus-1|libsystemd|libcap|libgcrypt|libgpg-error|libbsd|libmd)\.so'
SEARCH_PATH="$APPDIR/usr/lib:$QT_LIB:${LIBS_DIRS//:/:}"
for pass in 1 2 3 4; do
    added=0
    while IFS= read -r -d '' file; do
        while read -r dep; do
            [[ -z "$dep" ]] && continue
            base="$(basename "$dep")"
            [[ "$base" =~ $BLOCK_RE ]] && continue
            [[ -e "$APPDIR/usr/lib/$base" ]] && continue
            if [[ -e "$dep" ]]; then
                cp -L "$dep" "$APPDIR/usr/lib/$base"
                added=$((added + 1))
            else
                echo "!! missing dependency: $base (needed by $(basename "$file"))" >&2
            fi
        done < <(LD_LIBRARY_PATH="$SEARCH_PATH" ldd "$file" 2>/dev/null | awk '/=> \// {print $3} /^\t\// {print $1}')
    done < <(find "$APPDIR/usr/lib" "$APPDIR/usr/plugins" "$APPDIR/usr/qml" "$APPDIR/usr/bin" -type f \( -name '*.so*' -o -name 'enhanced-dualsense-gui' \) -print0)
    [[ "$added" -eq 0 ]] && break
done

# libopus is loaded with dlopen() by the Bluetooth bridge (controller speaker).
if [[ -f "$OPUS_LIB" && ! -e "$APPDIR/usr/lib/libopus.so.0" ]]; then
    cp -L "$OPUS_LIB" "$APPDIR/usr/lib/libopus.so.0"
fi

# The original BeamNG bridge also reads libasound.so.2 with dlopen() for USB
# haptics. It stays a system library on purpose (it talks to PipeWire/PulseAudio).

# qt.conf inside usr/bin is relative: keep only relative plugin paths in qt.conf.
find "$APPDIR/usr/plugins" -name '*.so' -exec chmod 644 {} +
find "$APPDIR/usr/qml" -name '*.so' -exec chmod 644 {} +

# ---- 5. Packaging safety checks ---------------------------------------------
echo "==> Checking the AppDir contents..."
for bad in libglib-2.0 libgobject-2.0 libgio-2.0 libgthread-2.0 libpcre2-8 libffi libdbus-1 libsystemd \
           libwayland-client libwayland-cursor libwayland-egl libxkbcommon libxcb.so libX11.so \
           libEGL.so libGL.so libGLX libGLdispatch libdrm libgbm libasound libpcre2-16; do
    if compgen -G "$APPDIR/usr/lib/$bad*" >/dev/null; then
        echo "error: host library '$bad' must not be bundled in the AppImage" >&2
        exit 1
    fi
done
for required in \
    "$APPDIR/AppRun" \
    "$APPDIR/usr/bin/enhanced-dualsense-gui" \
    "$APPDIR/usr/bin/enhanced-dualsense-hub" \
    "$APPDIR/usr/bin/enhanced-dualsense-usb" \
    "$APPDIR/usr/bin/enhanced-dualsense-bluetooth" \
    "$APPDIR/usr/lib/libQt6Quick.so.6" \
    "$APPDIR/usr/lib/libQt6WaylandClient.so.6" \
    "$APPDIR/usr/lib/libQt6XcbQpa.so.6" \
    "$APPDIR/usr/lib/libicuuc.so.73" \
    "$APPDIR/usr/lib/libopus.so.0" \
    "$APPDIR/usr/plugins/platforms/libqwayland-generic.so" \
    "$APPDIR/usr/plugins/platforms/libqwayland-egl.so" \
    "$APPDIR/usr/plugins/platforms/libqxcb.so" \
    "$APPDIR/usr/plugins/platforms/libqoffscreen.so" \
    "$APPDIR/usr/qml/QtQuick/Controls/Basic/qmldir" \
    "$APPDIR/usr/qml/QtQuick/Layouts/qmldir" \
    "$APPDIR/usr/qml/QtQuick/Window/qmldir" \
    "$APPDIR/usr/share/enhanced-dualsense/scripts/install-udev.sh" \
    "$APPDIR/usr/share/enhanced-dualsense/scripts/70-dualsense-bridge.rules" \
    "$APPDIR/usr/share/enhanced-dualsense/Enhanced_PS5_DualSense_Haptics_BeamNG_Mod.zip"; do
    if [[ ! -e "$required" ]]; then
        echo "error: required AppImage file missing: $required" >&2
        exit 1
    fi
done

# ---- 6. Build the AppImage --------------------------------------------------
echo "==> Building AppImage: $OUT"
rm -f "$OUT"
ARCH=x86_64 "$APPIMAGETOOL" --no-appstream --runtime-file "$RUNTIME_FILE" "$APPDIR" "$OUT"
chmod +x "$OUT"
echo "==> Done: $OUT ($(du -h "$OUT" | cut -f1))"
