# Enhanced PS5 DualSense Haptics - Native Linux Port

This is a native Linux port of
[Enhanced-PS5-DualSense-Haptics-Bridge](https://github.com/ragnarok179/Enhanced-PS5-DualSense-Haptics-Bridge)
by ragnarok179, for **Nobara / Fedora Linux, KDE Plasma / Wayland, and native Linux BeamNG.drive**.

No Wine, Proton, DSX, DS4Windows or Windows executable is used. The Bridge is
still written in Go and keeps the original architecture:

* the **BeamNG Lua mod is unchanged** (same UDP ports 6972 / 6974 / 6977 / 6978 / 6979,
  same wire protocol 43 and message formats);
* the **Common Feel Engine, haptic mixer, trigger encoder, gameplay physics,
  touchpad/motion processing, user settings, feel profile and Bluetooth 0x36
  packet format are the original code**;
* only the Windows-specific platform layer was replaced.

## What changed (Windows -> Linux)

| Windows component | Linux replacement |
|---|---|
| `hid_windows.go`, `usb_hid_windows.go` (SetupAPI / hid.dll / kernel32) | `hid_linux.go`: `/sys/class/hidraw` enumeration, `read()`/`write()` on `/dev/hidrawN`, `HIDIOCGFEATURE` ioctl, `Setpriority` for modest scheduling priority |
| `usb_main_windows.go` (WASAPI/GameInput 4-channel haptics) | `usb_main_linux.go` + `usb_audio_alsa_linux.go`: raw ALSA `hw:CARD=..,DEV=0`, S16_LE 4 channels @ 48 kHz (ch 1 = speaker, ch 2/3 = left/right haptic actuators), blocking low-latency writes, libasound loaded with `dlopen` (no `-devel` headers needed to build) |
| `bluetooth_main_windows.go` | `bluetooth_main_linux.go`: same single `0x36` HID writer, same 10.67 ms cadence, same CRC/state/haptic/Opus framing; the in-kernel `hid-playstation` driver and BlueZ handle the connection |
| `bluetooth_opus_ffmpeg_windows.go` (BeamNG FFmpeg DLLs) | `bluetooth_opus_linux.go`: `libopus.so.0` loaded with `dlopen`; same 48 kHz stereo CBR 160 kb/s, 10 ms / 480-sample / 200-byte frames, 512 -> 480 resampling |
| `bluetooth_radio_disconnect_windows.go` | `bluetooth_radio_disconnect_linux.go`: pairing feature `0x09` / HID serial + `bluetoothctl disconnect <MAC>` |
| `beamng_process_windows.go` | `beamng_process_linux.go`: BeamNG detected through `/proc` (see limitations for foreground focus) |
| `touchpad_mouse_windows.go` (SendInput) | `touchpad_mouse_linux.go`: virtual pointer through `/dev/uinput` (works on X11 and KDE Wayland); gesture, curve and tap logic is unchanged |
| `extended_input_stream_windows.go`, diagnostics, feature report `0x05` | `*_linux.go` equivalents on hidraw; motion calibration is read with `HIDIOCGFEATURE(0x05)` |
| `UPDATE_DUALSENSE.exe` | re-run `install_linux.sh` to update |
| BeamNG sample path discovery | `native_beamng_samples.go` now also checks Linux/Steam/Steam Deck libraries (`~/.local/share/Steam`, `~/.steam/steam`, `/steam`, `libraryfolders.vdf`) |

The Windows files are kept untouched, so the original Windows build is unchanged
(verified by cross-compiling with `GOOS=windows`).

## Requirements

* Nobara or Fedora Linux (x86_64), or another x86_64 distribution with glibc 2.39+ (AppImage build); KDE Plasma Wayland or X11
* **AppImage users need no Go, Qt, Python or compiler.** The AppImage includes the Go hub, both bridge binaries and the Qt 6 / QML runtime.
* Runtime on the target system (all present on a stock Nobara / Fedora KDE install):
  `libasound.so.2` (ALSA, loaded by `dlopen`; talks to PipeWire/PulseAudio),
  system Mesa (`libGL`/`libEGL`/`libGLX`/`libgbm`/`libdrm`) and the desktop's
  window-system libraries (`libwayland-*`, `libxkbcommon*`, `libxcb*`, `libX11*`),
  base desktop libraries (`glib2`: `libglib-2.0`/`libgthread-2.0`/`libpcre2-8`/`libffi`,
  `dbus-libs`, `systemd-libs`, `krb5-libs`), and a working Wayland or X11/XWayland
  session. For X11/XWayland the Qt xcb plugin also needs the host
  `libxcb-cursor`, `xcb-util-*` libraries (installed with KDE / Qt 6).
  These libraries are intentionally **not** bundled, so they always match the
  running desktop, GPU driver and host tools such as `pkexec`.
* Bundled in the AppImage: Qt 6 libraries, Qt plugins and QML modules, ICU,
  fontconfig/freetype, libpng, zlib family and `libopus.so.0` (Bluetooth speaker).
* Source build: Go 1.23+, gcc, make, Qt 6.7+ for the GUI/AppImage, `zip`, `appimagetool` + type2 runtime, `mksquashfs`
* Runtime libraries for the bridge binaries: `alsa-lib` (`libasound.so.2`), `opus` (`libopus.so.0`; bundled in the AppImage)
* PipeWire with `pactl` (optional, used for the default-sink warning and to try
  to set the DualSense card profile to `pro-audio`)
* Sony DualSense (PID `0ce6`) or DualSense Edge (PID `0df2`), USB or Bluetooth
* `bluetoothctl` (BlueZ) for the optional Bluetooth idle power-off feature
* The original BeamNG Lua mod

## Install

### AppImage (recommended, includes the Qt 6 / QML GUI)

```bash
chmod +x Enhanced-DualSense-Linux-x86_64.AppImage
./Enhanced-DualSense-Linux-x86_64.AppImage                 # opens the GUI and starts the haptic hub
./Enhanced-DualSense-Linux-x86_64.AppImage --headless      # bridge only, in this terminal (no GUI)
./Enhanced-DualSense-Linux-x86_64.AppImage --status        # JSON status of the running hub
./Enhanced-DualSense-Linux-x86_64.AppImage --install-mod   # copy the original BeamNG mod zip to the BeamNG mods folder
./Enhanced-DualSense-Linux-x86_64.AppImage --install-udev  # install controller permissions (asks for root)
```

One file, `Enhanced-DualSense-Linux-x86_64.AppImage`, contains the Go hub
(`enhanced-dualsense-hub`), the USB and Bluetooth bridge binaries, the Qt 6 / QML
GUI with its Qt runtime, the original BeamNG mod zip, the udev helper script,
icon and desktop entry. No Go, Python or Qt installation is needed.

**Do not run the AppImage with `sudo`.** Start it as your normal user. The app
asks for the administrator password only when it installs the udev rule. If it
is started through `sudo`, the launcher re-starts itself as the invoking user;
if that is not possible it stops with a clear message. The GUI, the hub and the
bridges never run as root.

* **First launch** shows a setup page: install controller permissions (udev,
  via `pkexec`), install the original BeamNG mod into
  `~/.local/share/BeamNG/BeamNG.drive/current/mods` (created when missing), and
  usage notes. Setup can be reopened from the **Setup** button at any time.
  Both buttons show the real state (Installed / Not installed) and can be used
  again to reinstall the mod.
* **Graphics:** hardware rendering (OpenGL through Qt Quick) is used first. If
  the graphics backend cannot start (for example `qt.qpa.wayland: EGL not
  available`, `Failed to create RHI`, SIGABRT), the launcher asks about the
  failed start, retries once with software rendering (`QT_QUICK_BACKEND=software`)
  and starts normally. You do not need to set any environment variable.
  Optional overrides: `EDS_GUI_RENDERER=software` (always software) or
  `EDS_GUI_RENDERER=hardware` (never fall back).
* **The GUI is optional.** Closing the window does not stop haptics: the hub
  and the bridge keep running in the background. Open the GUI again to control
  them, or use `--headless` / `--status`.
* **Desktop integration:** the AppImage contains `enhanced-dualsense.desktop`
  and the `enhanced-dualsense` icon. Tools such as AppImageLauncher, or KDE's
  “Add to Panel / Pin”, can integrate it into the application menu.
* **FUSE:** if FUSE is not available, run with `APPIMAGE_EXTRACT_AND_RUN=1`.
* **Writable config:** on Linux config lives in
  `$XDG_CONFIG_HOME/enhanced-dualsense` (default `~/.config/enhanced-dualsense`),
  override with `EDS_CONFIG_DIR`. The AppImage mount is never written to.

Rebuild the AppImage from source with:

```bash
QT_PREFIX=$HOME/Qt/6.7.2/gcc_64 bash Source/scripts/build_appimage.sh
```

### Source installer (CLI only)

```bash
git clone https://github.com/ragnarok179/Enhanced-PS5-DualSense-Haptics-Bridge.git
cd Enhanced-PS5-DualSense-Haptics-Bridge
./install_linux.sh
```

The script:

1. installs `golang gcc alsa-lib opus` with `dnf` when needed;
2. builds `Bridge/enhanced-dualsense-usb` and `Bridge/enhanced-dualsense-bluetooth`;
3. installs everything under `~/.local/share/enhanced-dualsense`
   (`Bridge/`, `Config/`, launcher, `LINUX.md`) and stages
   `Enhanced_PS5_DualSense_Haptics_Linux_Mod.zip`;
4. installs `/etc/udev/rules.d/70-dualsense-bridge.rules` (sudo) and reloads udev;
5. creates `enhanced-dualsense`, `enhanced-dualsense-usb`,
   `enhanced-dualsense-bluetooth` in `~/.local/bin`.

Options: `--no-deps`, `--no-udev`, `--prefix DIR`, `--bin-dir DIR`.
To update later, run `./install_linux.sh` again (or `git pull` first).
To build only: `bash Source/scripts/build_linux.sh` (outputs to `Bridge/`).

### BeamNG and controller setup

1. Install `~/.local/share/enhanced-dualsense/Enhanced_PS5_DualSense_Haptics_Linux_Mod.zip`
   in BeamNG's Mod Manager (the mod itself is unchanged from the original release).
2. **Disable BeamNG's native controller vibration** in the game settings.
3. In Steam, open **BeamNG.drive > Properties > Controller** and set
   **Disable Steam Input**. Steam Input must not manage the DualSense while the
   Bridge talks to it directly.
4. **USB haptics audio profile:** open KDE **System Settings > Sound > Configure**
   for the DualSense card and select **Pro Audio**. This exposes the 4-channel
   output where channels 2/3 drive the haptic actuators. The Bridge also tries
   `pactl set-card-profile <dualsense-card> pro-audio` automatically at USB start.
5. Connect the controller by USB (recommended first) or Bluetooth, then run:

```bash
enhanced-dualsense                # auto: USB first, then Bluetooth, auto-reconnect
enhanced-dualsense-usb            # force USB
enhanced-dualsense-bluetooth      # force Bluetooth
```

## Graphical interface (Qt 6 + QML)

The GUI is a small Qt 6 / QML application (`Source` of the GUI in `Linux/gui/`, built
with `qmake`). It never touches audio, HID or the haptic mixer directly. It talks
only to the Go hub over the local Unix socket
`$XDG_RUNTIME_DIR/enhanced-dualsense/control.sock` (fallback
`/tmp/enhanced-dualsense-<uid>/control.sock`) with newline-delimited JSON.

* The **hub** (`Source/hub/`) owns the control socket, scans
  `/sys/class/hidraw` for a DualSense (USB first, then Bluetooth), starts the
  matching bridge binary with `--launcher-auto --control-socket <private socket>`,
  polls its status and restarts it after a disconnect or hot-plug. It runs in
  the foreground (`--headless`) or detached (`--daemon`, started automatically by
  the GUI).
* **Bridge socket lifecycle (1.0.2):** the bridge socket is
  `$XDG_RUNTIME_DIR/enhanced-dualsense/bridge.sock` (fallback
  `/tmp/enhanced-dualsense-<uid>/bridge.sock`), always in the same folder as the
  hub control socket. The hub passes this exact path to the bridge with
  `--control-socket`. Each bridge creates its control socket **before**
  controller and audio setup, with a 0700 folder and a 0600 socket, and logs
  `Bridge control socket ready: …` / `closed: …`. If the socket cannot be
  created, the bridge exits with code 12 and the hub shows an error instead of
  running a bridge that cannot be controlled. While the socket is still
  starting, the hub reports `starting`, queues GUI override commands and sends
  them when the socket answers (no `bridge command failed` noise). A stale
  socket file is removed only after a connection test proves that nobody is
  listening on it; an active socket is never deleted, and a closing bridge or
  hub only removes its own socket file (inode check). The hub also removes a
  stale bridge socket after a bridge exit, stop, restart or shutdown, and logs
  each step in the hub log.
* Each bridge binary accepts the optional `--control-socket PATH` flag
  (`Source/control_server.go`). Commands: `ping`, `status`, `set_override`,
  `clear_override`, `shutdown`. The haptic engine, mixer, trigger encoder and
  telemetry protocol are unchanged.
* **GUI override layer** (`Source/gui_override.go`): the GUI sliders and switches
  override the in-game mod values for haptics master/surface/impact, L2 brake,
  ABS, R2 throttle, R2 effects and lighting while active. Overrides are applied
  when settings are read and are stored in
  `$XDG_CONFIG_HOME/enhanced-dualsense/gui_override.json`, so they survive a
  reconnect or hub restart. **Follow BeamNG settings** clears the override and
  returns control to the mod.

The GUI window shows:

* controller connection status, USB/Bluetooth transport and controller path;
* a clear banner and pulsing status badge when the controller disconnects or
  reconnects, and bridge errors;
* haptics master, surface texture and impacts strength (0–200 %) with enable
  switches;
* adaptive trigger strengths (L2 brake, ABS, R2 throttle, R2 dynamic effects)
  with enable switches;
* light bar enable + brightness;
* bridge start/stop, GUI override state, copy diagnostics, refresh;
* a diagnostics card (BeamNG telemetry state, trigger output, LED, HID writes,
  audio queue, uptime, hub log tail, errors) and a dark/light theme toggle.

The GUI follows the desktop colour scheme by default (KDE) and can be switched
manually with the **Dark/Light** button. Window and controls are responsive
(one column below 1020 px, two columns above).

### Installing permissions (udev) and the BeamNG mod

* **Permission button / `--install-udev`:** the app copies `install-udev.sh` and
  `70-dualsense-bridge.rules` into a small temporary folder and calls
  `pkexec --disable-internal-agent /usr/bin/bash <temp>/install-udev.sh [rule path]`
  with a **clean environment**: only `PATH`, `DISPLAY`, `WAYLAND_DISPLAY`,
  `XAUTHORITY`, `XDG_RUNTIME_DIR`, `DBUS_SESSION_BUS_ADDRESS`, desktop/theme
  variables and locale are passed on. `LD_LIBRARY_PATH`, `QT_*`, `QML_*`,
  `APPDIR`/`APPIMAGE` and `EDS_*` are removed, so `pkexec` and the host tools it
  starts always use the host libraries. The temporary folder is deleted after
  the helper ends.
* **Result detection:** success is read from the rule file itself: after the
  helper ends, the rule at `/etc/udev/rules.d/70-dualsense-bridge.rules` must
  exist and have the same content as the bundled rule. The hub reports the same
  check, so the setup page and the **Setup** button update to “Installed”.
* **Error messages:** the GUI distinguishes:
  * installed → “Controller permissions installed…”
  * already installed (same content) → no `pkexec` call is made; “already installed”
  * exit 126 / “Request dismissed” → “Permission request was cancelled.”
  * exit 127 with “Not authorized” → “Administrator authorization failed: the
    request was cancelled or the password was not accepted.” (KDE Plasma's polkit
    agent returns this code both when the dialog is closed and when the password
    is refused, so the text names both cases)
  * exit 127 with another message (for example “No authentication agent found.”)
    → “Administrator authorization could not be completed: …”
  * other non-zero exit → “Permission setup failed (exit N): <stderr>”
  * exit 0 without a matching rule → “The permission helper finished, but the
    rule file was not found or does not match …”
* **BeamNG mod:** the mods folder is always the profile home folder +
  `/.local/share/BeamNG/BeamNG.drive/current/mods` (or `EDS_BEAMNG_MODS_DIR`).
  The home folder comes from the real user (`SUDO_USER`, `DOAS_USER`,
  `PKEXEC_UID`, `LOGNAME` when the process is privileged), never `/root`. The
  ZIP is copied and verified (SHA-256 equal to the bundled ZIP; starts with the
  ZIP signature `PK`); the hub also rejects a mod file that is not a valid ZIP.
  “Reinstall original mod” / `--install-mod` copies it again to the correct place.

### Troubleshooting

| Symptom | Cause and fix |
|---|---|
| Window does not open; terminal shows `EGL not available`, `Failed to create RHI` or SIGABRT | The launcher retries with software rendering automatically. If you still see the error, run `EDS_GUI_RENDERER=software ./Enhanced-DualSense-Linux-x86_64.AppImage` and check your Mesa driver. |
| `QFont::fromString: Invalid description …` | Fixed in 1.0.1. The app no longer uses SF Pro Text or other hard-coded font families. It selects Noto Sans, Cantarell, Liberation Sans or DejaVu Sans (the system default when none is found) and the system fixed-width font for the log box. |
| Permission prompt fails with `libpcre2-8.so.0: no version information available` or `undefined symbol: g_string_copy` | Fixed in 1.0.1. These libraries are no longer bundled, and `pkexec` is always called with a clean environment. |
| Clicking “Install permissions” says cancelled although you approved it | Fixed in 1.0.1. The old code treated every exit 127 as “cancelled”; now success is checked on the rule file, and the message gives the real pkexec result. Make sure the KDE polkit agent (`polkit-kde-agent-1`) is running. |
| Bridge stays at “Starting…” and the log shows `dial unix .../bridge.sock: connect: no such file or directory` | Fixed in 1.0.2. The bridge now creates its control socket before controller/audio setup, the hub waits for socket readiness, queues early override commands, reports socket errors, and cleans stale sockets safely. Check the hub log for `bridge control socket ready` or the exit code of the bridge process. |
| `--install-udev` in a terminal says “No authentication agent found” | Start the command from your KDE desktop session (or run the GUI button), not from a bare TTY. |
| The GUI still shows “Not installed” after the password was accepted | Check that `/etc/udev/rules.d/70-dualsense-bridge.rules` exists and equals the bundled rule; press **Refresh**, or run `--install-udev` as your normal user. |
| The mod went to `/root/.local/share/BeamNG/...` earlier | It was started with `sudo`. Start the AppImage as your normal user and press “Reinstall original mod” in **Setup**; the old copy under `/root` is not used. |
| X11/XWayland start fails with a missing `xcb` plugin library | Install the host package that provides `libxcb-cursor` (on Fedora/Nobara it comes with Qt 6 / KDE). Wayland does not need it. |
| `dlopen` error for `libasound.so.2` | Install `alsa-lib` (part of a normal desktop). ALSA is not bundled because it must match PipeWire/PulseAudio. |
| `APPIMAGE_EXTRACT_AND_RUN=1` needed | FUSE is missing. Install FUSE or use that variable. |

### Tested without a DualSense (build environment)

* `EDS_GUI_SELFTEST=1` runs an automated GUI self-test (also used from the built
  AppImage): it starts the hub from the GUI, checks the control socket, installs
  the BeamNG mod zip from the bundled resources, verifies the ZIP is valid and
  identical to the bundled file, sets and clears a GUI override and verifies the
  stored/effective values, stops and restarts the bridge, and saves screenshots.
  **14/14 checks passed** from the 1.0.2 AppImage (offscreen Qt platform,
  software Qt Quick backend in the rebuilt test VM). The hardware OpenGL path
  and automatic software fallback were tested separately in 1.0.1 and are
  unchanged; the rebuilt VM had no real Mesa libraries, so only the software
  backend was exercised for the 1.0.2 GUI run.
* `EDS_GUI_SELFTEST=1 EDS_GUI_SELFTEST_UDEV=1` drives `installUdev()` against a
  fake `pkexec` on `PATH` and a test rule path (`EDS_UDEV_RULE_PATH`). **22/22
  checks passed** from the final AppImage: success, detection, no second pkexec
  call when already installed, exit 126 cancel, exit 127 “Not authorized”,
  exit 127 “No authentication agent found”, exit 3 helper failure, exit 0
  without a rule, clean environment passed to pkexec (no `LD_LIBRARY_PATH`,
  `QT_*`, `QML_*`, `EDS_*`, `APPDIR`, `APPIMAGE`, `LD_PRELOAD`), session
  variables kept, and removal of the temporary helper folder.
* Launcher graphics fallback, tested with a mock GUI in the built AppDir:
  EGL/RHI failure + SIGABRT → retried with `QT_QUICK_BACKEND=software` and
  exited 0; a working GUI that stays up → hardware path kept, no software
  retry; a non-graphics error (exit 5) → no retry, exit code kept; fallback
  that also fails → exit 134 from the software attempt; `EDS_GUI_RENDERER`
  forced software/hardware works.
* `--install-udev` (CLI) from the AppImage with the fake pkexec and a clean
  environment: rule written, exit 0. `--install-mod` with `SUDO_USER` set and a
  different `HOME`: the mod went to the passwd home of `SUDO_USER`, not to
  `HOME`. Starting as root (`unshare -r`): the launcher refused with a clear
  message and exit 1.
* The AppImage was launched with `APPIMAGE_EXTRACT_AND_RUN=1`: `--help`,
  `--version`, `--headless`, `--status`, `--install-mod` and both GUI self-tests
  worked. No bundled `libglib`, `libpcre2`, `libffi`, `libdbus`, `libsystemd`,
  `libwayland-*`, `libxcb*`, `libxkbcommon*`, `libEGL`/`libGL` or `libasound`.
  `ldd` against the simulated host libraries shows 0 missing dependencies.
* `Source/scripts/test_hub_integration.py` drives the hub through the same Unix
  socket protocol as the GUI, using a fake bridge child
  (`Source/hub/testdata/fake_bridge.py`) and the hub test hook
  `EDS_HUB_SIMULATE_CONTROLLER=USB`: **70/70 checks passed** in two sessions:
  spawn, status polling, override forwarding, simulated disconnect →
  `reconnecting` → respawn, override persistence across reconnect, clear
  override, stop/start, three repeated restarts, bridge control socket path and
  modes 0700/0600, stale bridge socket removal on exit/stop/shutdown, a GUI
  client that only closes its connection (hub and bridge stay running), and a
  slow-starting bridge: stale socket replaced, override sent while the socket is
  not ready is queued and delivered when it becomes ready, no `bridge command
  failed` errors, and the hub log records socket-ready timing.
* Go unit tests for the socket logic: `go test -tags usb .` and
  `go test -tags bluetooth .` pass (includes `control_server_test.go`: socket
  creation, 0700/0600 modes, directory repair, stale replacement, active socket
  refusal, close keeps a newer owner's socket); `go test ./hub` passes
  (`socket_test.go`: bridge socket path, stale/active/non-socket handling).
  `go vet ./hub` and `go vet -tags usb .` pass.
* Real USB bridge binary without a controller (no hardware available): it
  creates `bridge.sock` with mode 0600 before controller setup, prints the ready
  and closed lines, exits with code 1 (`No compatible USB DualSense detected`)
  and leaves no socket file behind.
* **Not tested:** the real window on KDE Wayland or X11/XWayland (the build
  container has no display server and no KDE session), the real polkit prompt
  and `/etc/udev/rules.d` write (no `pkexec`, no root, read-only system), the
  `sudo ./AppImage` re-launch as the invoking user (no root), and anything that
  needs a physical DualSense or BeamNG.drive.

## CLI and diagnostics

The Bridge binaries keep the original command-line interface:

```bash
enhanced-dualsense-usb --probe                # print connected USB controller
enhanced-dualsense-bluetooth --probe          # print connected Bluetooth controller
enhanced-dualsense-usb --list-audio           # list ALSA cards and the DualSense card
enhanced-dualsense-usb --show-feel-profile    # Common Feel profile info
enhanced-dualsense-usb --diagnostic-status    # 1 Hz runtime diagnostics (haptics, triggers, speaker)
enhanced-dualsense-usb --test-stereo          # left / right / center grip test
enhanced-dualsense-usb --test-extended-inputs # touchpad / buttons diagnostic
enhanced-dualsense-usb --test-motion-inputs   # gyro / accelerometer diagnostic (80 s)
enhanced-dualsense-usb --test-touchpad-mouse  # uinput mouse diagnostic
```

The Bluetooth binary accepts the same flags (plus `--restore-audio-haptics`).
Diagnostic flags are also passed through the launcher, for example
`enhanced-dualsense auto --diagnostic-status`.

For troubleshooting, `DUALSENSE_ALSA_DEVICE=hw:2,0` (or another ALSA PCM name)
overrides the automatic USB card detection.

## Feature status

"Ported" means the code path is implemented and compiles in the Linux build.
"Tested" lists what was actually executed automatically in the build
environment. **No physical DualSense or BeamNG installation was available in
the build environment, so on-controller effects were not physically felt or
measured.** Please verify each effect with the diagnostics listed above.

| Feature | Linux implementation | Automated test in this port |
|---|---|---|
| HD stereo haptics (USB, 48 kHz canonical path) | ALSA 4-channel S16_LE, haptic L/R on channels 2/3 | mixing test + real libasound `null` PCM write test pass; physical output not tested |
| HD stereo haptics (Bluetooth, 3 kHz in `0x36`) | unchanged original 48k->3k adapter + single `0x36` writer | original mixer/pipeline tests pass; `0x36` frame format unchanged; physical output not tested |
| Road surfaces, suspension, bumps, tyres, impacts, airborne | original `gameplay_effects.go` / `haptic_mixer.go` untouched | original unit tests pass |
| Adaptive triggers: brake, ABS, wheel lock, throttle, wheelspin, TCS, shifts, airborne | original `dualsense_reports.go` / `gameplay_effects.go`, same HID output reports | original trigger/mixer tests pass; physical triggers not tested |
| Gear-shift haptics/trigger cut | original | original unit tests pass |
| Dynamic RGB / RPM / rev-limiter lighting | original: BeamNG mod owns lighting; Bridge sends the same RGB state fields | unchanged |
| Controller speaker, collision sounds (USB) | original sample decode + voice mixer, written to ALSA channel 1 | voice mixer + sample decode code unchanged; physical speaker not tested |
| Controller speaker, collision sounds (Bluetooth) | libopus 48 kHz stereo CBR 160 kb/s, 200-byte frames in `0x36` | real libopus test passes (200 bytes, TOC `0xF4`); physical speaker not tested |
| Touchpad input (bindings), touchpad mouse mode | hidraw input stream + `/dev/uinput` virtual mouse | protocol/gesture tests pass; uinput not testable in the build container |
| Gyroscope / accelerometer / motion inputs | hidraw input stream + feature `0x05` calibration via ioctl | motion math tests pass; physical IMU not tested |
| Create / PS / Mute / Edge buttons | same extended input stream | unchanged |
| Mic-mute LED sync | original `mic_mute_led.go`; process presence from `/proc` | original tests pass; focus behavior differs (see limitations) |
| Automatic detection and reconnection | `run-dualsense.sh` and the Go hub / Qt GUI: USB -> Bluetooth scan on hot-plug/disconnect, auto-restart of the bridge | hub integration test with simulated controller and fake bridge passes (70 checks, including restarts and stale/active socket handling); real controller hot-plug not tested |
| Bridge socket lifecycle | shared path (`control.sock` folder + `bridge.sock`), bridge creates socket before controller/audio setup, hub waits for ready and queues commands, safe stale-socket cleanup, logs; start/stop/restart/shutdown paths | Go socket tests and hub integration tests pass (70/70); real USB bridge tested only up to controller detection (no DualSense in build VM); real DualSense + BeamNG session not tested |
| Qt 6 / QML GUI + hub IPC | `Linux/gui/` + `Source/hub/` + `Source/control_server.go`; Unix socket JSON protocol | GUI self-test from the AppImage passes (offscreen); not viewed on a real KDE desktop |
| Automatic graphics fallback | `AppRun` starts with hardware rendering, retries with `QT_QUICK_BACKEND=software` on EGL/RHI/Qt platform start-up failure | mock-GUI tests pass (fallback, no fallback, hardware kept, forced modes); real KDE Wayland/XWayland not tested |
| udev installation from the GUI | `Backend::installUdev` → clean-env `pkexec` → `install-udev.sh`, state checked on the rule file | 22/22 checks with a fake pkexec pass; real polkit prompt and rule write not tested |
| AppImage packaging | `Source/scripts/build_appimage.sh` (host libraries excluded, packaging checks); single `Enhanced-DualSense-Linux-x86_64.AppImage` | built; launched with extract-and-run: headless, status, mod install, both GUI self-tests pass; 0 missing deps against host libraries |
| Bluetooth idle power-off | BlueZ `bluetoothctl disconnect` | not tested with a controller |
| On-screen/Windows updater | not ported; update by re-running `install_linux.sh` | n/a |

### Known limitations (not silently removed)

* **No physical hardware verification.** All haptic, trigger, speaker, IMU and
  touchpad effects still need a real DualSense + BeamNG test on your machine.
* **Foreground-window detection on Linux/Wayland:** there is no portable API for
  it without extra desktop-specific dependencies. The Bridge reports a running
  BeamNG as foreground and relies on the mod's focus packets (`DMB2`) for real
  focus loss. Mic-mute LED release after a crash still works; the unfocused
  fallback is less strict than on Windows.
* **PipeWire ownership:** the USB haptics path opens the raw ALSA `hw:` device.
  If PipeWire/WirePlumber keeps the card busy, the Bridge retries for about
  two seconds and then reports an ALSA error. Set the card profile to
  **Pro Audio**, stop other playback to the DualSense, and retry.
* **Bluetooth `0x36` audio reports** require the mainline `hid-playstation`
  driver and a DualSense firmware that accepts `0x36` over Bluetooth (the same
  mechanism used by DS5Dongle/XephyLon). If your Bluetooth adapter or kernel
  does not forward `0x36`, use USB.
* **Controller speaker on USB** needs the internal speaker unmuted; the Bridge
  sends the same audio-control HID report as the original. On Linux the kernel
  `hid-playstation` driver also controls speaker/mic routing; if there is no
  sound, check the card's mixer state.
* **Auto-update:** the Windows `UPDATE_DUALSENSE.exe` updater is intentionally
  not ported. Re-run `install_linux.sh` after `git pull`.
* **Bluetooth idle power-off** depends on `bluetoothctl` being installed.
* **Diagnostic text** may still mention Windows in untouched messages (for
  example the BeamNG mod UI labels). These labels are harmless.
* **Graphical desktop not exercised here:** the GUI and AppImage were verified
  with Qt's `offscreen` platform only. The real Wayland and X11/XWayland
  platforms, the native KDE theme detection, the `sudo ./AppImage` re-launch
  and the real `pkexec` polkit prompt (with `/etc/udev/rules.d` write) were not
  run in the build container (no display server, no `pkexec`, no root).
* **Host libraries are required (not bundled):** the AppImage relies on the
  desktop's Mesa (`libGL`/`libEGL`/`libGLX`), Wayland/X11/XCB/xkbcommon, GLib,
  PCRE2, libffi, D-Bus, systemd-libs, ALSA and (for X11) `libxcb-cursor`.
  These are installed on a normal Nobara/Fedora KDE system. On Wayland,
  without working hardware rendering, the automatic software fallback is used.
* **KDE polkit cancellation code:** KDE Plasma's polkit agent reports a closed
  dialog as exit 127 with “Not authorized”, the same as a refused password, so
  the GUI message names both cases. Exit 126 (“Request dismissed”) is reported
  as a plain cancellation.

* **FUSE:** like most AppImages, mounting needs FUSE; without it start the file
  with `APPIMAGE_EXTRACT_AND_RUN=1`.
* **GUI override scope:** the GUI controls the four haptic strengths, the four
  trigger strengths, haptics/trigger enable switches and the light bar. It does
  not duplicate every in-game mod option (bindings, touchpad mouse, idle
  power-off, speaker categories); those stay in the BeamNG mod settings.
* **libasound.so.2 is not bundled:** it must exist on the system (it does on
  Fedora/Nobara and most desktops) and must match the running PipeWire/PulseAudio
  setup. `libopus.so.0` is bundled for the Bluetooth speaker path.

## Removal

```bash
./uninstall_linux.sh                # removes Bridge, wrappers, udev rule
./uninstall_linux.sh --keep-config  # keeps ~/.local/share/enhanced-dualsense/Config
```

Then remove the mod in BeamNG's Mod Manager if you no longer want it.

## Attribution and license

This port keeps the original **MIT License** (`LICENSE`) and attribution to
ragnarok179 / Enhanced-PS5-DualSense-Haptics-Bridge. Linux transport behaviour
was informed by the public community documentation and tools referenced for this
task: flok/pydualsense and ASOwnerYT/pydualsensex (MIT), the mainline Linux
`hid-playstation` driver, DS5Dongle / XephyLon dualsense-bt-haptics protocol
notes, and the ALSA / Opus public APIs.
