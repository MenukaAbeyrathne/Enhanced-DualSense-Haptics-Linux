# Changelog

All notable changes to the native Linux port of Enhanced PS5 DualSense Haptics.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/). This Linux port is based on the upstream **Enhanced PS5 DualSense Haptics Bridge V1.51** (protocol 43, unchanged BeamNG Lua mod).

## [1.0.2] - 2026-12-29

### Fixed

- **Bridge control socket lifecycle.** The hub no longer stays at `Starting… - USB` with `dial unix .../bridge.sock: connect: no such file or directory`.
  - Each bridge now creates its control socket **before** controller and audio setup, in a `0700` folder with a `0600` socket, and logs when the socket is ready and when it closes.
  - If the bridge cannot create its control socket, it exits with code 12 and the hub shows an error. A bridge never runs without a working control socket.
  - The hub waits for socket readiness before it reports the bridge as running. GUI override commands sent during startup are queued and delivered when the socket answers, so there is no `bridge command failed` noise.
  - Stale socket cleanup probes the socket first. An active socket is never removed. A closing bridge or hub only removes its own socket (inode check), so it cannot delete a newer owner's socket.
  - The hub also removes a stale bridge socket after a bridge exit, stop, restart or shutdown and logs each step.
- Bridge control socket path is always `bridge.sock` in the same folder as the hub control socket (`control.sock`). The hub passes this exact path to the bridge.

### Added

- Hub diagnostics show the bridge socket path. Hub status includes `hub.bridge_socket`.
- Bridge exit code `12` for control socket creation failure.
- Go unit tests for socket creation, directory repair, stale replacement, active socket refusal and close safety.
- Hub integration tests for slow bridge startup, stale socket replacement, queued commands and repeated restarts.

### Changed

- GUI version, hub version and AppImage version report `1.0.2`.
- Documentation and troubleshooting entries for the socket lifecycle.
- First GitHub-ready project layout: contribution guides, issue templates, CI workflow, screenshots and release documentation.

## [1.0.1] - 2026-12-28

### Fixed

- **Graphics start-up crash.** Host graphics and desktop libraries are no longer bundled in the AppImage. If hardware rendering cannot start (for example missing EGL or RHI failure), `AppRun` retries once with software rendering (`QT_QUICK_BACKEND=software`) without any environment variables. Optional overrides: `EDS_GUI_RENDERER=software` and `EDS_GUI_RENDERER=hardware`.
- **Permission helper failures.** `pkexec` and its helper now run with a clean environment. `LD_LIBRARY_PATH`, `QT_*`, `QML_*`, `APPIMAGE`, `APPDIR` and `EDS_*` are removed, so host tools use host libraries only.
- **udev state detection.** The setup page checks the real rule file at `/etc/udev/rules.d/70-dualsense-bridge.rules` and does not call `pkexec` again when the same rule is already installed.
- **Permission result messages.** A closed or refused polkit prompt, a missing agent and a helper failure now give different, accurate messages. Success is checked on the installed rule file, not only on the exit code.
- **BeamNG mod location.** The mod is installed into the real logged-in user's mods folder, never into `/root`. Copy verification checks the SHA-256 and the ZIP signature.
- **Fonts.** Removed the hard-coded SF Pro Text font. The GUI picks Noto Sans, Cantarell, Liberation Sans or DejaVu Sans and the system fixed-width font for the log box.
- **Packaging checks.** The AppImage build fails if a blocked host library is bundled or a required runtime file is missing.

### Added

- GUI setup page with controller permissions, BeamNG mod installation and usage notes.
- GUI self-test (`EDS_GUI_SELFTEST=1`) with optional screenshots, and a udev helper self-test.
- udev helper script with a clean `pkexec` invocation and temporary helper folder cleanup.

## [1.0.0] - 2026-12-28

### Added

- First native Linux port of the upstream Enhanced PS5 DualSense Haptics Bridge.
- Linux platform layer for:
  - DualSense HID access through `/sys/class/hidraw` and `/dev/hidrawN`.
  - USB haptics and controller speaker through raw ALSA 4-channel PCM (48 kHz, 16-bit).
  - Bluetooth haptics and speaker through the single `0x36` HID report and `libopus` (48 kHz stereo CBR).
  - Touchpad mouse mode through `/dev/uinput`.
  - BeamNG process detection through `/proc`.
- Go hub (`enhanced-dualsense-hub`) with a local Unix control socket, USB-first controller detection, automatic bridge start, restart and reconnect, and status polling.
- Qt 6 / QML graphical interface with haptic and trigger controls, light bar, connection status, diagnostics and dark/light theme.
- Single-file AppImage with the Go hub, both bridges, the Qt runtime and the original BeamNG mod zip.
- Source installer and uninstaller scripts for Fedora and Nobara.
- CLI diagnostics and Linux port documentation.

[1.0.2]: ../../releases/tag/v1.0.2
