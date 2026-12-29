# Enhanced DualSense Haptics for Linux

Native Linux port of [Enhanced PS5 DualSense Haptics](https://github.com/ragnarok179/Enhanced-PS5-DualSense-Haptics-Bridge) by ragnarok179. It brings DualSense haptics, adaptive triggers, lighting, controller speaker, touchpad, motion inputs and extra buttons to **BeamNG.drive on Linux**, without Wine, Proton, DSX or DS4Windows.

The original BeamNG Lua mod is unchanged. The haptic engine, mixer, trigger encoder and wire protocol are the original project code. Only the Windows platform layer was replaced with a Linux layer (hidraw, ALSA, `libopus`, `/dev/uinput`).

The release ships as **one AppImage** with the Go hub, the USB and Bluetooth bridges, an optional Qt 6 / QML graphical interface, the original BeamNG mod zip and the udev helper. Go, Qt, Python and a compiler are not needed to run it.

## Features

- **HD stereo haptics** — road surfaces, suspension, bumps, impacts, tyres and airborne feedback.
- **Adaptive triggers** — braking, ABS, wheel lock, throttle, wheelspin, TCS, shifts and airborne feedback.
- **Dynamic lighting** — engine RPM and rev-limiter RGB lighting driven by the mod.
- **Controller speaker** — BeamNG collision sounds.
- **Bindable touchpad inputs** — one-finger and two-finger touch and movement, plus touchpad mouse mode.
- **Bindable motion inputs** — rotation, gyroscope, tilt, orientation and acceleration.
- **Extra DualSense buttons** — Create/Share, PlayStation (with Steam Input disabled) and Mute in button or toggle mode.
- **Automatic connection handling** — USB first, Bluetooth as fallback, automatic restart and reconnect after a disconnect or hot-plug.
- **Optional Qt 6 / QML GUI** — connection status, haptic and trigger strengths, light bar brightness, GUI overrides, diagnostics, dark/light theme and first-run setup. Closing the window does not stop haptics.
- **First-run setup** — installs controller permissions (udev) through `pkexec` and installs the original BeamNG mod into the real user's mods folder.
- **Single-file AppImage** — includes the Go hub, both bridges, the Qt runtime and resources.

> **Testing note:** This release has been manually tested on the maintainer's Nobara Linux system with a physical Sony DualSense connected over USB and BeamNG.drive. The maintainer confirmed that the AppImage launches, detects the controller, starts the bridge and works with the in-game BeamNG integration during actual use. Automated tests also pass. Some optional features and other connection modes have not been independently verified; see [Testing status](#testing-status) and [Known limitations](#known-limitations).

## Screenshots

All screenshots are genuine captures of the **1.0.2 AppImage** with Qt's `offscreen` platform and the software Qt Quick backend, saved by the built-in GUI self-test (`EDS_GUI_SELFTEST=1`). The automated build container had no display server. The **Controller detected over USB** and **Diagnostics panel** captures use the hub's simulated-controller test hook (`EDS_HUB_SIMULATE_CONTROLLER=USB`) and the bundled fake test bridge. They show the real UI and simulated data path; they are not photographs or measurements from the separate manual hardware test described below.

![Main window waiting for a controller](docs/screenshots/main.png)

*Main window with no controller attached. The GUI starts the hub automatically.*

![Controller connected over USB](docs/screenshots/controller-usb.png)

*Controller connected over USB (simulated test controller) with the diagnostic values populated.*

![First-run setup screen](docs/screenshots/setup.png)

*First-run setup screen for controller permissions and the original BeamNG mod.*

![Lighting and diagnostics panel](docs/screenshots/diagnostics.png)

*Lighting & diagnostics card (crop of the USB capture).*

## Installation

The recommended way is the AppImage. Full details, dependencies, source installation and uninstallation are in [`INSTALL.md`](INSTALL.md).

```bash
# 1. Download from the latest GitHub release:
#    Enhanced-DualSense-Linux-x86_64.AppImage
#    (optionally verify it with SHA256SUMS)
chmod +x Enhanced-DualSense-Linux-x86_64.AppImage

# 2. Start it as your normal user (never with sudo):
./Enhanced-DualSense-Linux-x86_64.AppImage
```

On first launch the setup page opens. Click **Install permissions** and **Reinstall original mod**, then click **Continue**.

Command-line options of the same file:

```bash
./Enhanced-DualSense-Linux-x86_64.AppImage                  # GUI and background hub
./Enhanced-DualSense-Linux-x86_64.AppImage --headless       # hub and bridges only, in this terminal
./Enhanced-DualSense-Linux-x86_64.AppImage --status         # JSON status of the running hub
./Enhanced-DualSense-Linux-x86_64.AppImage --install-mod    # install the original BeamNG mod
./Enhanced-DualSense-Linux-x86_64.AppImage --install-udev   # install controller permissions (asks for root)
./Enhanced-DualSense-Linux-x86_64.AppImage --help
./Enhanced-DualSense-Linux-x86_64.AppImage --version
```

If FUSE is not available, start it with `APPIMAGE_EXTRACT_AND_RUN=1`.

A source installer for a CLI-only install is also included:

```bash
./install_linux.sh            # Fedora/Nobara packages, build, udev rule, command wrappers
enhanced-dualsense            # auto: USB first, then Bluetooth
```

## Quick start

1. **Install the AppImage** and make it executable.
2. **Install controller permissions** from the setup page or with `./Enhanced-DualSense-Linux-x86_64.AppImage --install-udev`.
3. **Install the original BeamNG mod** from the setup page or with `./Enhanced-DualSense-Linux-x86_64.AppImage --install-mod`, or copy the mod zip into BeamNG's Mod Manager yourself.
4. In BeamNG.drive, **disable native controller vibration** and enable the mod.
5. In Steam, open **BeamNG.drive → Properties → Controller** and choose **Disable Steam Input**.
6. Connect the DualSense over **USB** first.
7. Start the AppImage. The header should show **Haptics active · USB**.
8. Start BeamNG.drive and load a vehicle. The **BeamNG telemetry** row should change to **Live**.

The launch order does not matter. Closing the GUI does not stop the hub or the bridge. Run the AppImage again to reopen the window and control the running hub.

## USB and Bluetooth

### USB connection

1. Connect the DualSense or DualSense Edge with a **data** USB cable (a charge-only cable is not enough).
2. The udev rule gives your user access to the DualSense hidraw device. Without it the bridge reports a permission error.
3. Set the DualSense sound card to the **Pro Audio** profile in KDE: **System Settings → Sound → Configure → Pro Audio**. This exposes the 4-channel output where channels 2 and 3 drive the haptic actuators. The bridge also tries `pactl set-card-profile <card> pro-audio` when it starts.
4. Start the bridge or GUI. The hub detects the controller over USB first.
5. The controller speaker needs the internal speaker unmuted. The bridge sends the same audio-control HID report as the original Windows bridge; the kernel mixer state can also affect it.

Use `DUALSENSE_ALSA_DEVICE=hw:2,0` (or another ALSA PCM name) if automatic card detection picks the wrong card. The source bridge binary can list cards with `enhanced-dualsense-usb --list-audio`.

### Bluetooth connection

1. Pair and connect the controller with KDE Bluetooth, `blueman` or `bluetoothctl`.
2. The mainline Linux `hid-playstation` driver must own the controller and create a `/dev/hidrawN` device. The udev rule covers the Bluetooth HID bus too.
3. Start the bridge or GUI. When no USB controller is present, the hub scans for a Bluetooth DualSense.
4. Bluetooth haptics and speaker use output report `0x36`, the same method as DS5Dongle and the original bridge. Your kernel and DualSense firmware must accept `0x36` over Bluetooth. If audio or haptics are missing over Bluetooth, test with USB first.
5. The Bluetooth speaker path uses bundled `libopus` (48 kHz stereo CBR Opus in `0x36`).
6. The optional Bluetooth idle power-off feature needs `bluetoothctl` (BlueZ).

Bluetooth audio quality and range depend on the adapter and the system. USB is the recommended connection for first tests.

## BeamNG.drive setup

1. **Install the mod.**
   - AppImage: `./Enhanced-DualSense-Linux-x86_64.AppImage --install-mod`, or use **Reinstall original mod** on the setup page.
   - The default destination is `~/.local/share/BeamNG/BeamNG.drive/current/mods/Enhanced_PS5_DualSense_Haptics_BeamNG_Mod.zip`. The folder is created if needed. Override it with `EDS_BEAMNG_MODS_DIR`.
   - Source install: use the staged `Enhanced_PS5_DualSense_Haptics_Linux_Mod.zip` in the install folder, or the AppImage option above.
   - You can also zip `BeamNG-Mod/` yourself and install it through BeamNG Mod Manager.
2. Enable **Enhanced PS5 DualSense Haptics** in BeamNG's Mod Manager.
3. **Disable BeamNG's native controller vibration** in the game settings.
4. **Disable Steam Input** for BeamNG.drive in Steam.
5. Open the mod settings in BeamNG with **O**, or **Pause → Mods → DualSense Haptics Settings**.
6. Start the bridge first, then BeamNG, or the other way round. The mod and bridge use the unchanged localhost UDP protocol on ports 6972, 6974, 6977, 6978 and 6979.
7. Do not run DSX, DS4Windows or another tool that controls the DualSense at the same time.

The mod's own settings (surfaces, triggers, lighting, speaker, touchpad, motion, mic mute, bindings) are in the mod settings UI. The AppImage GUI adds a separate override layer on top.

## Configuration and customization

| Item | Default | How to change |
|---|---|---|
| Config folder | `$XDG_CONFIG_HOME/enhanced-dualsense` (usually `~/.config/enhanced-dualsense`) | `EDS_CONFIG_DIR` |
| GUI override file | `gui_override.json` in the config folder | GUI switches and sliders; **Follow BeamNG settings** clears it |
| BeamNG mods folder | `~/.local/share/BeamNG/BeamNG.drive/current/mods` | `EDS_BEAMNG_MODS_DIR` |
| Hub control socket | `$XDG_RUNTIME_DIR/enhanced-dualsense/control.sock` | `EDS_CONTROL_SOCKET` |
| Bridge control socket | `bridge.sock` in the same folder as the control socket | set by the hub |
| Feel profile | `Config/feel_profile_v1.json` | edit the profile for your install |
| GUI renderer | hardware first, automatic software fallback | `EDS_GUI_RENDERER=software` or `hardware` |
| ALSA device (USB) | auto-detected DualSense card | `DUALSENSE_ALSA_DEVICE=hw:2,0` |

**GUI overrides.** When you move a slider or switch in the GUI, the value overrides the in-game mod value for that effect while the override is active. The override is saved to `gui_override.json` and survives a reconnect or hub restart. **Follow BeamNG settings** removes the override and returns control to the mod. The GUI covers the four haptic strengths, the four trigger strengths, the enable switches and the light bar. Bindings, touchpad mouse mode, idle power-off and speaker categories stay in the BeamNG mod settings.

**Theme.** The GUI follows the desktop colour scheme by default and has a **Dark/Light** button.

**Hub log.** The GUI shows the last hub log lines in the diagnostics card. `./Enhanced-DualSense-Linux-x86_64.AppImage --status` returns the same state as JSON, including `hub.bridge_socket` and the recent log.

## Troubleshooting

See [`TROUBLESHOOTING.md`](TROUBLESHOOTING.md) for the full list and diagnostic commands. Common items:

- **The window does not open / EGL or RHI error:** the launcher retries with software rendering automatically. You can force it with `EDS_GUI_RENDERER=software`. Check your Mesa driver if it still fails.
- **Bridge stays at "Starting…":** fixed in 1.0.2. Check the hub log for `bridge control socket ready` and the bridge exit code. Exit code 12 means the bridge could not create its control socket.
- **Controller not detected:** check the udev rule, reconnect the controller and check `/dev/hidraw*` permissions.
- **Permission prompt fails or says cancelled:** start from your KDE desktop session, make sure the KDE polkit agent is running, and check the message text. The GUI distinguishes a cancelled prompt from an authorization failure and from a helper error.
- **No haptics over USB:** set the card to **Pro Audio**, stop other playback to the DualSense and check that PipeWire does not hold the card.
- **No feedback in BeamNG:** confirm the mod is enabled, press **Ctrl+L** to reload Lua, disable native vibration and Steam Input, and check the **BeamNG telemetry** row.
- **`APPIMAGE_EXTRACT_AND_RUN=1` needed:** FUSE is missing.

## Supported platforms

| Platform | Status |
|---|---|
| Nobara Linux and Fedora Linux, x86_64 | Primary target. Developed and packaged for these distributions; manually tested on Nobara Linux. |
| KDE Plasma desktop | Manually tested on my Nobara installation. |
| KDE Plasma on Wayland | Primary desktop target. The maintainer's tested Nobara setup uses KDE Plasma; other Wayland configurations have not been independently verified. |
| KDE Plasma on X11 / XWayland | Supported by the launcher and Qt xcb plugin. Needs host `libxcb-cursor` and `xcb-util-*` (normally installed with KDE); not independently tested for this release. |
| Other x86_64 distributions with glibc 2.39+ and the required host libraries | Not tested. The AppImage needs the desktop's Mesa, Wayland/X11/XCB, GLib, D-Bus, systemd-libs and ALSA libraries. |
| Physical Sony DualSense over USB | Manually tested on Nobara Linux with BeamNG.drive. |
| DualSense Edge | Supported by the code, but not independently tested on hardware. |
| Windows | Not this release. See the [upstream project](https://github.com/ragnarok179/Enhanced-PS5-DualSense-Haptics-Bridge). |

The AppImage does not bundle host libraries such as Mesa, Wayland/X11/XCB, GLib, PCRE2, libffi, D-Bus, systemd-libs, ALSA or `libxcb-cursor`. This is intentional: they must match your desktop, GPU driver and tools such as `pkexec`.

## Known limitations

- **Feature coverage is not exhaustive.** Core USB controller operation and the BeamNG integration have been manually tested on Nobara Linux with a physical DualSense. Individual peripheral features and edge cases—including IMU, touchpad mouse, extra button bindings, microphone mute and reconnect behaviour—have not all been independently tested. Use the diagnostics listed in [`TROUBLESHOOTING.md`](TROUBLESHOOTING.md) when investigating issues.
- **Automated desktop testing was headless.** The build-container GUI checks used Qt's `offscreen` platform and software backend. Separately, the maintainer launched and used the application in the Nobara KDE Plasma desktop. Other desktop configurations, the `sudo ./AppImage` relaunch, real polkit authorization and system-wide `/etc/udev/rules.d` installation were not covered by the automated container tests.
- **Foreground-window detection on Wayland.** There is no portable API without desktop-specific dependencies. The bridge treats a running BeamNG as foreground and relies on the mod's focus packets for real focus loss. Mic-mute LED release after a crash still works, but the unfocused fallback is less strict than on Windows.
- **PipeWire ownership.** USB haptics opens the raw ALSA device. If PipeWire or WirePlumber holds the DualSense card busy, the bridge retries for about two seconds and then reports an ALSA error. Use the **Pro Audio** profile and stop other playback to the controller.
- **Bluetooth `0x36` reports** need the mainline `hid-playstation` driver and a DualSense firmware that accepts `0x36` over Bluetooth. If your kernel or controller does not forward it, use USB.
- **Controller speaker on USB** needs the internal speaker unmuted, and the kernel `hid-playstation` driver also controls speaker/mic routing. Check the card mixer state if there is no sound.
- **Auto-update.** The Windows `UPDATE_DUALSENSE.exe` updater is not ported. Re-run `install_linux.sh` after `git pull` for a source install, or download the new AppImage.
- **GUI override scope.** The GUI controls the haptic strengths, trigger strengths, enable switches and light bar. It does not duplicate every in-game mod option.
- **KDE polkit cancellation code.** KDE Plasma's polkit agent reports a closed dialog as exit 127 with "Not authorized", the same as a refused password, so the GUI message names both cases. Exit 126 is reported as a plain cancellation.
- **FUSE.** Like most AppImages, mounting needs FUSE. Without it, start the file with `APPIMAGE_EXTRACT_AND_RUN=1`.
- **Diagnostic text.** Some untouched diagnostic strings and mod UI labels may still mention Windows. They are harmless.
- **Bluetooth idle power-off** depends on `bluetoothctl`.
- **Host libraries are required.** See [Supported platforms](#supported-platforms).

## Testing status

Version 1.0.2 was manually tested separately on my Nobara Linux installation with a physical Sony DualSense connected over USB and BeamNG.drive. The AppImage launched, detected the controller, started the bridge and worked with the in-game BeamNG integration in that setup.

The automated checks listed below were run on the 1.0.2 source and AppImage in an Ubuntu 24.04 build container. That container had no display server, KDE session, physical DualSense or BeamNG installation; its results are therefore reported separately from the manual hardware and game test.

| Check | Result |
|---|---|
| Go unit tests: `go test ./...`, `-tags usb .`, `-tags bluetooth .` | Pass |
| `go vet`: default, `-tags usb .`, `-tags bluetooth .` | Pass, no findings |
| Hub integration test with fake bridge and simulated controller (`Source/scripts/test_hub_integration.py`) | **70/70 checks pass** (normal flow and slow-start/stale-socket session) |
| GUI self-test from the 1.0.2 AppImage (`EDS_GUI_SELFTEST=1`, offscreen Qt, software backend) | **14/14 checks pass**; **18/18** when run against the simulated-controller hub |
| udev helper self-test with fake `pkexec` (`EDS_GUI_SELFTEST_UDEV=1`) | **22/22 checks pass** (success, already installed, cancel, denied, no agent, helper error, no rule, clean environment) |
| BeamNG mod metadata tests | 6 tests pass |
| Compatibility index and update safety checks | Pass (`V1.51`, protocol 43) |
| BeamNG Lua contract tests | 11/11 pass |
| BeamNG UI lifecycle and settings contract tests (Node.js) | Pass |
| Windows cross-compile of USB and Bluetooth test binaries | Pass |
| AppImage launch (`APPIMAGE_EXTRACT_AND_RUN=1`), `--version`, `--status`, `--install-mod`, `--headless`, both GUI self-tests | Pass |
| AppImage executable bit and SHA-256 verification | Pass |
| Source package build with the documented Go commands | Pass |

**Not covered by the automated build-environment tests:**

- Extended peripheral testing: IMU, touchpad, touchpad mouse (`/dev/uinput`), extra button bindings, mic-mute LED, and USB/Bluetooth hot-plug and reconnect across different hardware and systems. The core USB controller and BeamNG integration were manually tested separately.
- Additional BeamNG vehicles, gameplay scenarios and edge cases beyond the maintainer's manual end-to-end test.
- Real KDE Plasma Wayland and X11/XWayland window startup and hardware OpenGL rendering in the Ubuntu build container (the GUI self-tests there used the offscreen platform and software backend). The application was separately launched and used on the maintainer's Nobara KDE Plasma desktop.
- Real `pkexec` polkit prompt and system-wide write to `/etc/udev/rules.d` in the automated container (the automated helper test used a fake `pkexec` and a test rule path).
- `sudo ./AppImage` relaunch as the invoking user (not tested in the build container).
- Small-screen responsive layout below 1020 px (the layout code has a single-column mode; it was not visually tested).
- Physical Bluetooth operation and Bluetooth idle power-off with `bluetoothctl`.

`LINUX.md` contains the detailed port notes and the full feature-status table.

## Credits and license

- **Original project:** Enhanced PS5 DualSense Haptics Bridge by **Ragnarok179** — https://github.com/ragnarok179/Enhanced-PS5-DualSense-Haptics-Bridge
- **Linux port:** platform layer, hub, Qt 6 / QML GUI, AppImage packaging and documentation.
- **Protocol and research references:** pydualsense / pydualsensex, SAxense, Gamepad-Core / Dualsense-Multiplatform, SDL, the Linux `hid-playstation` driver, DS5Dongle, XephyLon dualsense-bt-haptics and LinuxAudio4Dualsense5. See [`THIRD-PARTY-NOTICES.md`](THIRD-PARTY-NOTICES.md) for licenses and attribution.

This project is released under the **MIT License**. See [`LICENSE`](LICENSE).

Bundled third-party components in the AppImage (Qt 6, ICU, libopus) keep their own licenses; see [`THIRD-PARTY-NOTICES.md`](THIRD-PARTY-NOTICES.md).

## Documentation

- [`INSTALL.md`](INSTALL.md) — installation, dependencies, udev, USB, Bluetooth, BeamNG and removal
- [`BUILDING.md`](BUILDING.md) — build from source and create the AppImage
- [`TROUBLESHOOTING.md`](TROUBLESHOOTING.md) — known issues and diagnostic commands
- [`CONTRIBUTING.md`](CONTRIBUTING.md) — how to report bugs, submit fixes and test hardware
- [`SECURITY.md`](SECURITY.md) — how to report a vulnerability
- [`CHANGELOG.md`](CHANGELOG.md) — version history
- [`LINUX.md`](LINUX.md) — detailed Linux port notes, architecture and feature status
- [`THIRD-PARTY-NOTICES.md`](THIRD-PARTY-NOTICES.md) — licenses and attribution
- [`docs/PUBLISHING.md`](docs/PUBLISHING.md) — suggested GitHub settings and release upload steps
- [`Source/docs/`](Source/docs/) — wire protocol, architecture and transport calibration notes
