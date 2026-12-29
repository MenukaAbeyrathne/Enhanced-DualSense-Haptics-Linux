# Troubleshooting

This page lists known problems and useful diagnostic commands for the Linux port.

Start with these checks:

```bash
# Version
./Enhanced-DualSense-Linux-x86_64.AppImage --version

# Status of the running hub (JSON, includes log tail and bridge socket path)
./Enhanced-DualSense-Linux-x86_64.AppImage --status

# Controller node and permissions
ls -l /dev/hidraw*
cat /sys/class/hidraw/hidraw*/device/uevent | grep -E 'HID_ID|HID_NAME'

# Installed udev rule
cat /etc/udev/rules.d/70-dualsense-bridge.rules

# Sound cards and profiles
pactl list cards short
pactl list cards | grep -E 'Name:|Active Profile:'

# Recent kernel messages about the controller
journalctl -k -b --no-pager | grep -iE 'dualsense|playstation|hidraw' | tail -30
```

For a source install, the bridge binaries also have diagnostics:

```bash
enhanced-dualsense-usb --probe
enhanced-dualsense-bluetooth --probe
enhanced-dualsense-usb --list-audio
enhanced-dualsense-usb --diagnostic-status
enhanced-dualsense-usb --show-feel-profile
enhanced-dualsense-usb --test-stereo
enhanced-dualsense-usb --test-extended-inputs
enhanced-dualsense-usb --test-motion-inputs
enhanced-dualsense-usb --test-touchpad-mouse
```

The Bluetooth binary accepts the same flags, plus `--restore-audio-haptics`. Diagnostic flags also pass through the source launcher, for example `enhanced-dualsense auto --diagnostic-status`.

## Common problems

### The AppImage does not start

- Make it executable: `chmod +x Enhanced-DualSense-Linux-x86_64.AppImage`.
- If FUSE is missing, run it with `APPIMAGE_EXTRACT_AND_RUN=1 ./Enhanced-DualSense-Linux-x86_64.AppImage`.
- Check that your user can read and execute the file. Do not run it with `sudo`.

### The window does not open (EGL, RHI or SIGABRT)

The launcher starts with hardware rendering (Qt Quick / OpenGL) and retries once with software rendering (`QT_QUICK_BACKEND=software`) when the graphics backend fails to start. No environment variable is needed for normal use.

If it still fails:

```bash
EDS_GUI_RENDERER=software ./Enhanced-DualSense-Linux-x86_64.AppImage
```

`EDS_GUI_RENDERER=hardware` disables the fallback. Check that your Mesa drivers are installed and that the session is a working Wayland or X11/XWayland session. For X11/XWayland, install the host package that provides `libxcb-cursor` and `xcb-util-*` (normally installed with KDE / Qt 6).

### The bridge stays at "Starting…" or the log shows `dial unix .../bridge.sock: connect: no such file or directory`

This was fixed in version 1.0.2. The bridge now creates its control socket before controller and audio setup, the hub waits for socket readiness, queues early GUI commands and cleans stale sockets safely.

Check the hub log in the GUI diagnostics card, or run `--status` and read the `log` array. Useful lines:

- `bridge control socket ready after ...` — the bridge socket is ready and how long it took.
- `queued until it is ready` / `queued bridge command delivered ...` — a GUI command was sent during startup and delivered later.
- `removed stale bridge socket ...` — a dead socket file was cleaned up.
- `bridge exited with code 12` — the bridge could not create its control socket.
- `bridge control socket ready: ... (mode 0600)` from the bridge's own stdout.

If the problem persists, attach the full `--status` output to a bug report. Check that the runtime folder is writable:

```bash
ls -ld "${XDG_RUNTIME_DIR:-/run/user/$(id -u)}/enhanced-dualsense"
```

The folder must belong to your user and have mode `0700`. Do not run the AppImage as root; a socket created by root cannot be used by your user.

### Controller is not detected over USB

1. Use a data cable, not a charge-only cable. Check `lsusb | grep -i 054c`.
2. Check that the udev rule is installed and matches the bundled rule.
3. Reconnect the controller. The GUI and hub check the rule file at `/etc/udev/rules.d/70-dualsense-bridge.rules`.
4. Check `ls -l /dev/hidraw*`. You need read and write access (`crw-rw----+` with your user in the ACL, or ownership by your user/group).
5. Look for the controller in `/sys/class/hidraw`:

   ```bash
   for d in /sys/class/hidraw/hidraw*; do echo "$d: $(cat "$d/device/uevent" | grep -E 'HID_NAME|HID_ID' | tr '\n' ' ')"; done
   ```

   DualSense USB is vendor `054c`, product `0ce6`; DualSense Edge is `0df2`.
6. Run `./Enhanced-DualSense-Linux-x86_64.AppImage --status`. The `controller` object must have `"present": true` with transport `USB`.

### Permissions are still denied after installing the udev rule

Reconnect the controller or run:

```bash
sudo udevadm control --reload-rules
sudo udevadm trigger --subsystem-match=hidraw --subsystem-match=misc
```

If `/dev/uinput` is still not accessible for touchpad mouse mode, log out and back in. Confirm the rule file exists and equals `Linux/70-dualsense-bridge.rules` from the source ZIP.

### The permission prompt is cancelled or authorization fails

The AppImage calls `pkexec` with a clean environment. It needs a running polkit authentication agent. On KDE Plasma, check that `polkit-kde-agent-1` is running and start the command from your KDE desktop session, not from a bare TTY.

Messages you may see:

| Message | Meaning |
|---|---|
| `Controller permissions installed…` | The helper wrote the rule and the file matches the bundled rule. |
| `already installed` | The rule file already matches; no password was requested. |
| `Permission request was cancelled.` | `pkexec` returned exit 126 ("Request dismissed"). |
| `Administrator authorization failed: the request was cancelled or the password was not accepted.` | `pkexec` returned exit 127 with "Not authorized". KDE Plasma uses this for both a closed dialog and a refused password. |
| `Administrator authorization could not be completed: …` | `pkexec` returned exit 127 with another message, for example "No authentication agent found." |
| `Permission setup failed (exit N): …` | The helper failed. The message includes the helper's error text. |
| `The permission helper finished, but the rule file was not found or does not match …` | The helper exited 0 but `/etc/udev/rules.d/70-dualsense-bridge.rules` is missing or different. |

If the GUI still shows **Not installed** after a successful prompt, check the rule file path and press **Refresh**.

### The mode was installed into `/root/...` earlier

The AppImage was started with `sudo` or from a root shell. Start it as your normal user. Open the **Setup** page and press **Reinstall original mod**. The old copy under `/root` is not used.

The source installer and the AppImage refuse to run the GUI, hub or bridges as root. When started with `sudo`, the launcher tries to re-launch as the invoking user.

### No haptics over USB, or an ALSA error

The USB path opens the raw ALSA `hw:` device. PipeWire or another player can hold the card busy.

1. Set the DualSense card to **Pro Audio** (KDE: **System Settings → Sound → Configure → Pro Audio**).
2. Stop other audio playback to the DualSense.
3. Check the card profile:

   ```bash
   pactl list cards short
   pactl set-card-profile <card> pro-audio
   ```

4. If automatic card detection is wrong, override the ALSA device:

   ```bash
   enhanced-dualsense-usb --list-audio
   DUALSENSE_ALSA_DEVICE=hw:2,0 enhanced-dualsense-usb
   ```

   Use the card and device numbers from `--list-audio` or `aplay -l`.

5. Restart the bridge (GUI **Stop bridge** / **Start bridge**, or restart the hub).

### Bridge runs but BeamNG gives no feedback

- Confirm the mod is enabled in BeamNG's **Mod Manager**.
- Press **Ctrl+L** in BeamNG to reload Lua. If it still fails, restart BeamNG.
- Disable BeamNG's native controller vibration.
- Disable Steam Input for BeamNG.drive in Steam: **Properties → Controller**.
- Check that the mod zip is in the correct mods folder and is a valid ZIP (the AppImage verifies it on install).
- In the GUI, the **BeamNG telemetry** row must show **Live** while a vehicle is loaded. If it says "Waiting for BeamNG telemetry", the bridge runs but the game does not send packets. Check that BeamNG loads the mod (the mod uses localhost UDP ports 6972/6974/6977/6978/6979).
- Do not run DSX, DS4Windows or another tool that writes to the DualSense at the same time.

### Bluetooth haptics or speaker do not work

- Check that the mainline `hid-playstation` driver owns the controller (`lsmod | grep playstation`, kernel log lines).
- Bluetooth haptics use output report `0x36`. This requires kernel and DualSense firmware support. Test over USB to separate controller problems from Bluetooth problems.
- The speaker path uses `libopus`. The AppImage bundles `libopus.so.0`; a source install uses the system `opus` package.
- Pairing or reconnecting can be done with KDE Bluetooth or `bluetoothctl`.
- Bluetooth idle power-off needs `bluetoothctl`.

### The controller speaker is silent over USB

The internal speaker must be unmuted. On Linux the kernel `hid-playstation` driver also controls speaker/mic routing. Check the card's mixer state (`alsamixer`, select the DualSense card) and the **Controller speaker** row in the GUI (Enabled / Muted, volume). The bridge sends the same audio-control HID report as the original Windows bridge.

### `libpcre2-8.so.0: no version information available` or `undefined symbol: g_string_copy`

This was fixed in version 1.0.1. The AppImage no longer bundles GLib/PCRE2 or other host libraries, and `pkexec` is called with a clean environment. If you see this with an older AppImage, download 1.0.2.

### `QFont::fromString: Invalid description ...`

Fixed in version 1.0.1. The GUI no longer uses hard-coded font names. It picks Noto Sans, Cantarell, Liberation Sans or DejaVu Sans, and the system fixed-width font for the log box. Install a normal desktop font package if no sans font is available.

### `dlopen` error for `libasound.so.2`

Install `alsa-lib` (Fedora/Nobara) or `libasound2` (Debian/Ubuntu). ALSA is not bundled because it must match the running PipeWire/PulseAudio setup.

### The GUI is closed but haptics stopped

Closing the window does not stop haptics by design: the hub and bridge keep running in the background. If haptics stop, either the controller disconnected, BeamNG stopped sending telemetry, or someone pressed **Stop bridge**. Run the AppImage again to reopen the GUI and check the state. `--status` shows the current state without opening a window.

### Stopping the background hub

The hub stays alive after the GUI closes so haptics can continue. It exits on logout. To stop it manually, send the `shutdown` command to the control socket:

```bash
SOCK="${XDG_RUNTIME_DIR:-/run/user/$(id -u)}/enhanced-dualsense/control.sock"
printf '{"id":"t","cmd":"shutdown"}\n' | socat - UNIX-CONNECT:"$SOCK"
```

Without `socat`, run `./Enhanced-DualSense-Linux-x86_64.AppImage --headless` and press Ctrl+C if you started the hub in that terminal, or log out of the desktop session.

## Collecting diagnostics for a bug report

1. Open the GUI and click **Copy diagnostics** (or run `--status`).
2. Include the version (`--version`), Linux distribution and version, desktop and session type (Wayland/X11), controller model, connection type and firmware version if known.
3. Include the hub log lines from the diagnostics card, especially lines with `bridge`, `socket` and `exited with code`.
4. Remove personal paths, user names and any secrets before posting.
5. Open a GitHub issue with the **Bug report** template.
