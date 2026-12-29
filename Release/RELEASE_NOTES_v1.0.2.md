# Enhanced DualSense Haptics for Linux — v1.0.2

**Release tag:** `v1.0.2`
**Base:** upstream Enhanced PS5 DualSense Haptics Bridge V1.51 (protocol 43, unchanged BeamNG Lua mod)
**Platform:** Linux x86_64 (built and configured for Nobara / Fedora, KDE Plasma, Wayland and X11/XWayland)

This is the first public GitHub release package of the native Linux port. It includes the tested AppImage, the complete source repository and checksums.

## Highlights

- **No Wine, Proton, DSX or DS4Windows.** The Go hub and bridge binaries talk to the DualSense directly through hidraw, ALSA (USB haptics), `libopus` (Bluetooth speaker) and `/dev/uinput` (touchpad mouse).
- **Single-file AppImage** with the Go hub, USB and Bluetooth bridges, the Qt 6 / QML GUI and its Qt runtime, the original BeamNG mod zip, udev helper, icon and desktop entry.
- **Optional GUI.** Closing the window does not stop haptics. The hub and bridge keep running.
- **Unchanged BeamNG Lua mod.** The original mod, Common Feel Engine, haptic mixer, trigger encoder and wire protocol 43 are preserved.

## Fixed in 1.0.2

- Fixed the bridge control socket lifecycle that could leave the hub at `Starting… - USB` with `dial unix .../bridge.sock: connect: no such file or directory`.
  - Bridges create `bridge.sock` before controller and audio setup, with a `0700` folder and a `0600` socket.
  - A bridge that cannot create its socket exits with code 12 and the hub reports an error.
  - The hub waits for socket readiness, queues GUI override commands during startup and logs the socket-ready delay.
  - Stale socket removal probes the socket first and never deletes an active socket. Closing processes only remove their own socket (inode check).
- Added hub diagnostics for the bridge socket path and richer logs.
- Added Go socket unit tests and a slow-start hub integration scenario.

## Assets

| File | Purpose |
|---|---|
| `Enhanced-DualSense-Linux-x86_64.AppImage` | Tested application binary |
| `Enhanced-DualSense-Linux-v1.0.2-Source.zip` | Complete source repository |
| `SHA256SUMS` | SHA-256 checksums of the AppImage and source ZIP |

## Install

```bash
chmod +x Enhanced-DualSense-Linux-x86_64.AppImage
./Enhanced-DualSense-Linux-x86_64.AppImage
```

Do not run the AppImage with `sudo`. Start it as your normal user. See `INSTALL.md` for full instructions.

## Verification

Verified in the build environment (Ubuntu 24.04 container, no physical DualSense, no real KDE session):

- Go unit tests: default, `-tags usb`, `-tags bluetooth` — pass.
- `go vet`: default, `-tags usb`, `-tags bluetooth` — pass.
- Hub integration test with the fake bridge and simulated controller — 70/70 checks pass.
- GUI self-test from the 1.0.2 AppImage (Qt offscreen, software Qt Quick backend) — 14/14 checks pass; 18/18 with the simulated-controller session.
- udev helper self-test with a fake `pkexec` — 22/22 checks pass.
- BeamNG mod metadata tests — 6 tests pass.
- Compatibility index and update safety checks — pass.
- Lua contract tests — 11/11 pass.
- BeamNG UI lifecycle and settings contract tests — pass.
- Windows cross-compile of the USB and Bluetooth test binaries — pass.
- AppImage executable, reports version `1.0.2`, and its SHA-256 checksum was verified.

**Not verified:** physical DualSense haptics, triggers, lighting, speaker, IMU, touchpad and mic-mute behaviour with BeamNG.drive; the real KDE Wayland/X11 window; the real polkit prompt and `/etc/udev/rules.d` write; the `sudo ./AppImage` relaunch. See `README.md` and `LINUX.md` for the full status.

## Known limitations

See the **Known limitations** section in `README.md`. The most important ones are:

- No physical DualSense or BeamNG test was possible in the build environment.
- Foreground-window detection on Wayland is less strict than on Windows.
- USB haptics uses the raw ALSA device, so PipeWire must not hold the DualSense card (use the Pro Audio profile).
- Bluetooth `0x36` haptics need the mainline `hid-playstation` driver and a compatible DualSense firmware.
- The AppImage needs the desktop's host graphics, window-system, GLib, D-Bus and ALSA libraries. These are not bundled on purpose.
- The Windows auto-updater is not ported. Re-run `install_linux.sh` to update a source install.

## Checksums

Use the `SHA256SUMS` asset from this release:

```bash
sha256sum -c SHA256SUMS
```
