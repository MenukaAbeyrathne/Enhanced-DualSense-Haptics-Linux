# Building from source

This document explains how to build the Go bridge and hub, the Qt 6 / QML GUI, the source installer and the AppImage. It also lists the test commands.

The Linux port keeps the upstream Windows source files, so Windows builds from the upstream project still work in principle. This guide covers the Linux build.

## Repository layout

```text
Source/                     Go module (bridge, hub, launcher, updater, tests)
  hub/                      Supervisor, control socket, socket tests
  internal/                 Build info and compatibility model
  scripts/                  Build, packaging and integration test scripts
  tests/                    Go, Lua, Python and Node test files
  docs/                     Protocol and architecture notes
Linux/gui/                  Qt 6 / QML GUI (qmake project)
Linux/appimage/             AppRun, desktop entry, udev helper
Linux/70-dualsense-bridge.rules
BeamNG-Mod/                 Original BeamNG Lua mod and assets
Config/                     Default feel profile
Release/                    Release notes
docs/                       Screenshots, publishing notes
```

## 1. Dependencies

### Go bridge and hub

- **Go 1.23 or newer** (the release was built with Go 1.23.12)
- **gcc** (cgo is used for the Linux USB audio layer)
- **GNU Make** (optional, for convenience)
- Runtime libraries: `alsa-lib` (`libasound.so.2`) and `opus` (`libopus.so.0`)

On Fedora / Nobara:

```bash
sudo dnf install golang gcc make alsa-lib opus
```

On Debian / Ubuntu (for CI or development):

```bash
sudo apt-get install golang-go gcc make libasound2 libopus0
```

The Go module has no third-party Go dependencies; it uses the standard library only.

### Qt 6 / QML GUI

- **Qt 6.7 or newer** with the modules Core, Gui, Qml, Quick and Quick Controls 2 (the release used Qt 6.7.2, `gcc_64`).
- `qmake` (or `qmake6`) and `make`
- A C++17 compiler

On Fedora / Nobara (package names vary by release):

```bash
sudo dnf install qt6-qtbase-devel qt6-qtdeclarative-devel
```

On Ubuntu 24.04:

```bash
sudo apt-get install qt6-base-dev qmake6 qt6-declarative-dev
```

The GUI links to Qt shared libraries and needs the desktop's normal graphics and window-system libraries at runtime.

### AppImage packaging (optional)

- `appimagetool`
- the AppImage type 2 runtime file
- `mksquashfs` (from `squashfs-tools`)
- `zip`
- `patchelf` (optional, removes the build rpath)
- `libopus.so.0` to bundle for the Bluetooth speaker path

### Tests (optional)

- Python 3 (hub integration test, metadata tests, compatibility scripts)
- Lua 5.4 runtime library (`liblua5.4.so.0`, for the Lua contract tests)
  - Fedora / Nobara: `lua-libs`
  - Debian / Ubuntu: `liblua5.4-0`
- Node.js 20 or newer (BeamNG UI contract tests)
- `sha256sum` (coreutils)

## 2. Build the Go binaries

```bash
bash Source/scripts/build_linux.sh
```

This builds into `Bridge/` (override with `BRIDGE_OUT_DIR`):

| File | Build tags | Purpose |
|---|---|---|
| `Bridge/enhanced-dualsense-usb` | `usb` | USB/ALSA bridge |
| `Bridge/enhanced-dualsense-bluetooth` | `bluetooth` | Bluetooth bridge |
| `Bridge/enhanced-dualsense-hub` | none | Supervisor and control socket |

Equivalent commands from `Source/`:

```bash
export CGO_ENABLED=1
go build -trimpath -buildvcs=false -ldflags "-s -w" -tags usb -o ../Bridge/enhanced-dualsense-usb .
go build -trimpath -buildvcs=false -ldflags "-s -w" -tags bluetooth -o ../Bridge/enhanced-dualsense-bluetooth .
CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags "-s -w" -o ../Bridge/enhanced-dualsense-hub ./hub
```

`CGO_ENABLED=0` would disable the cgo ALSA path; keep it enabled for the USB bridge.

## 3. Run the tests

From `Source/`:

```bash
# Go unit tests
go test ./...
go test -race ./...
go test -count=1 -tags usb .
go test -count=1 -tags bluetooth .

# Static checks
go vet ./...
go vet -tags usb .
go vet -tags bluetooth .

# Python metadata, compatibility and update-safety checks
python3 -m unittest discover -s tests -p 'test_*.py'
python3 scripts/generate_compatibility.py --repo-root .. --check
python3 scripts/validate_update_safety.py --repo-root ..

# BeamNG Lua contract tests (needs liblua5.4.so.0)
python3 tests/run_lua_tests.py

# BeamNG UI contract tests (needs Node.js)
node tests/ui_lifecycle.test.cjs
node tests/ui_settings_contract.test.cjs

# Hub integration test with the fake bridge and simulated controller
CGO_ENABLED=0 go build -o /tmp/enhanced-dualsense-hub ./hub
python3 scripts/test_hub_integration.py /tmp/enhanced-dualsense-hub
```

The hub integration test expects **70/70 checks** to pass. It needs no controller and no root.

### Windows cross-compile check (optional)

```bash
cd Source
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go test -c -tags bluetooth -o /tmp/tests-bluetooth.exe .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go test -c -tags usb -o /tmp/tests-usb.exe .
```

## 4. Build the Qt 6 / QML GUI

```bash
cd Linux/gui
mkdir -p build
cd build
qmake6 ../eds_gui.pro      # or: qmake ../eds_gui.pro
make -j"$(nproc)"
```

The binary is `Linux/gui/build/enhanced-dualsense-gui`.

To run it against a hub and bundled resources from the source tree, start the hub separately or use the AppImage build. The GUI finds its resources through `EDS_RESOURCE_DIR` or next to the executable; see `Linux/gui/src/backend.cpp` for the lookup order.

## 5. Build the AppImage

The script builds the Go binaries, the GUI, stages the resources and bundles Qt. Read the header of `Source/scripts/build_appimage.sh` before the first run.

```bash
cd <repository-root>
QT_PREFIX="$HOME/Qt/6.7.2/gcc_64" bash Source/scripts/build_appimage.sh
```

Output: `Enhanced-DualSense-Linux-x86_64.AppImage` in the repository root (override with `OUT`).

### Environment overrides

| Variable | Default | Meaning |
|---|---|---|
| `QT_PREFIX` | `$HOME/Qt/6.7.2/gcc_64` | Qt `gcc_64` installation prefix |
| `OUT` | `$repo/Enhanced-DualSense-Linux-x86_64.AppImage` | Output AppImage path |
| `APPIMAGETOOL` | `/tmp/appimgtools/squashfs-root/AppRun` | `appimagetool` binary |
| `RUNTIME_FILE` | `/tmp/appimgtools/type2-runtime` | AppImage type 2 runtime |
| `MKSQUASHFS_DIR` | `/tmp/appimgtools/sq/usr/bin` | Folder that contains `mksquashfs` |
| `PATCHELF` | `/tmp/appimgtools/pe/usr/bin/patchelf` | `patchelf` binary (optional) |
| `LIBS_DIRS` | `/tmp/qtlibs` | Colon-separated folders with non-Qt dependency libraries |
| `OPUS_LIB` | `/tmp/rtlibs/root/usr/lib/x86_64-linux-gnu/libopus.so.0` | `libopus.so.0` to bundle |
| `SKIP_GUI_BUILD` | `0` | Set to `1` to reuse `Linux/gui/build/enhanced-dualsense-gui` |

### What the script does

1. Builds the USB bridge, Bluetooth bridge and hub into `Source/dist/Enhanced-DualSense.AppDir/usr/bin`.
2. Builds the GUI with `qmake` from `QT_PREFIX` and copies it (optionally stripping the rpath with `patchelf`).
3. Copies the icon, desktop entry, `AppRun`, udev helper and rule, feel profile, docs and version file.
4. Zips `BeamNG-Mod/` into the bundled original mod ZIP.
5. Copies the Qt 6 libraries, plugins (Wayland, XCB, offscreen, image formats, etc.) and QML modules.
6. Copies the non-Qt dependency closure, but **never** bundles host libraries: glibc, libstdc++/libgcc, Mesa/GL/EGL/GBM/DRM/Vulkan, Wayland, XKB, XCB, X11, GLib/GIO/GObject, PCRE2, libffi, D-Bus, systemd-libs, ALSA. Qt, ICU, fontconfig/freetype, libpng, brotli, zlib and libopus stay bundled.
7. Runs packaging safety checks: blocked host libraries must be absent and a list of required files must exist.
8. Calls `appimagetool` to write the AppImage and marks it executable.

The release AppImage was built with this script on a Linux x86_64 build container with Go 1.23.12 and Qt 6.7.2. The Qt library copy step is written for the Qt 6.7.2 shared library names; if you use another Qt version, check the versioned file names in the script.

### Where to get the packaging tools

- **appimagetool and the type 2 runtime:** download the continuous or a pinned release from the AppImageKit / appimagetool project (https://github.com/AppImage/appimagetool and https://github.com/AppImage/type2-runtime). You can extract the `appimagetool` AppImage with `--appimage-extract` to get `squashfs-root/AppRun`, then point `APPIMAGETOOL` and `RUNTIME_FILE` at the files.
- **mksquashfs:** from your distribution's `squashfs-tools` package. `appimagetool`'s extracted `squashfs-root` also ships one. Set `MKSQUASHFS_DIR` to its folder.
- **patchelf:** from your distribution's `patchelf` package, or set `PATCHELF` to an empty/nonexistent path to skip rpath stripping.
- **libopus:** from your distribution's `opus` package (`/usr/lib64/libopus.so.0` on Fedora, `/usr/lib/x86_64-linux-gnu/libopus.so.0` on Debian/Ubuntu). Set `OPUS_LIB` to its path.

### Verify the built AppImage

```bash
chmod +x Enhanced-DualSense-Linux-x86_64.AppImage
APPIMAGE_EXTRACT_AND_RUN=1 ./Enhanced-DualSense-Linux-x86_64.AppImage --version
APPIMAGE_EXTRACT_AND_RUN=1 ./Enhanced-DualSense-Linux-x86_64.AppImage --help
sha256sum Enhanced-DualSense-Linux-x86_64.AppImage
```

## 6. Build the source installer

The source installer does not need the AppImage tools:

```bash
./install_linux.sh --no-deps --no-udev --prefix /tmp/eds-install
```

This installs a CLI build into `/tmp/eds-install`. Run it without `--no-deps`/`--no-udev` when you want the normal system install.

## 7. GUI self-tests (optional)

The built GUI and the AppImage contain a self-test (`EDS_GUI_SELFTEST=1`). It starts the hub, checks the control socket, installs the bundled mod into `EDS_BEAMNG_MODS_DIR`, checks the override path, stops and starts the bridge and optionally saves screenshots. It needs Qt and a writable `XDG_RUNTIME_DIR`.

```bash
T=$(mktemp -d)
mkdir -p "$T/run/enhanced-dualsense" "$T/home" "$T/cfg" "$T/mods"
env XDG_RUNTIME_DIR="$T/run" HOME="$T/home" EDS_CONFIG_DIR="$T/cfg" EDS_BEAMNG_MODS_DIR="$T/mods" \
    EDS_GUI_SELFTEST=1 EDS_GUI_SCREENSHOT="$T/main.png" EDS_GUI_SCREENSHOT_SETUP="$T/setup.png" \
    ./Enhanced-DualSense-Linux-x86_64.AppImage
```

On a desktop, run the same test with `QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software` to avoid opening a window. Stop the hub it leaves running by sending `{"id":"t","cmd":"shutdown"}` to `$T/run/enhanced-dualsense/control.sock`, or log out.

The udev helper self-test uses a fake `pkexec` on `PATH`, a test rule path (`EDS_UDEV_RULE_PATH`) and `EDS_GUI_SELFTEST_UDEV=1`. See `Linux/gui/src/backend.cpp` (`selftestUdevStep`) for the expected fake helper files.

## 8. Version numbers

The Linux port version appears in:

- `Source/hub/main.go` (`hubVersion`)
- `Linux/gui/src/backend.h` (`appVersion`)
- `Linux/gui/src/main.cpp`
- `Source/scripts/build_appimage.sh` (`VERSION`)
- `Linux/appimage/AppRun` (fallback version)

The upstream bridge display version (`V1.51`) is read from `Source/internal/buildinfo/buildinfo.go` and is separate from the Linux port version.
