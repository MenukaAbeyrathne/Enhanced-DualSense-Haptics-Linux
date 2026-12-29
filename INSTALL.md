# Installation

This guide covers **Nobara Linux, Fedora Linux** and compatible RPM-based desktop distributions (x86_64, KDE Plasma). Other x86_64 distributions may work if the host libraries listed below are present, but they are not tested.

Choose one of these methods:

1. **AppImage (recommended)** — one file, includes the GUI, hub, bridges and Qt runtime.
2. **Source installer** — builds the bridge and hub on your machine. CLI only, no GUI.

Never start the application as root or with `sudo`. The GUI, hub and bridges run as your normal user. Root is requested only for the udev rule.

## 1. AppImage installation

### Download

From the GitHub **Releases** page, download:

- `Enhanced-DualSense-Linux-x86_64.AppImage`
- `SHA256SUMS`

Verify the download:

```bash
sha256sum -c SHA256SUMS
```

### Make it executable

```bash
chmod +x Enhanced-DualSense-Linux-x86_64.AppImage
```

### Run

```bash
./Enhanced-DualSense-Linux-x86_64.AppImage
```

The first launch opens the setup page. Click **Install permissions** (udev) and **Reinstall original mod** (BeamNG), then click **Continue**. You can reopen the setup page with the **Setup** button at any time.

### Move it to a permanent place (optional)

The AppImage can stay in `~/Applications` or `~/bin`. Example:

```bash
mkdir -p ~/Applications
mv Enhanced-DualSense-Linux-x86_64.AppImage ~/Applications/
chmod +x ~/Applications/Enhanced-DualSense-Linux-x86_64.AppImage
~/Applications/Enhanced-DualSense-Linux-x86_64.AppImage
```

The AppImage contains `enhanced-dualsense.desktop` and the application icon. Tools such as AppImageLauncher, or KDE's "Add to Panel / Pin", can add it to the application menu.

### Command-line options

```bash
./Enhanced-DualSense-Linux-x86_64.AppImage                  # open the GUI, start the background hub
./Enhanced-DualSense-Linux-x86_64.AppImage --headless       # run the hub and bridges in this terminal
./Enhanced-DualSense-Linux-x86_64.AppImage --status         # print hub status as JSON
./Enhanced-DualSense-Linux-x86_64.AppImage --install-mod    # install the original BeamNG mod
./Enhanced-DualSense-Linux-x86_64.AppImage --install-udev   # install controller permissions
./Enhanced-DualSense-Linux-x86_64.AppImage --help
./Enhanced-DualSense-Linux-x86_64.AppImage --version
```

If FUSE is missing, run:

```bash
APPIMAGE_EXTRACT_AND_RUN=1 ./Enhanced-DualSense-Linux-x86_64.AppImage
```

### AppImage runtime dependencies

The AppImage bundles Qt 6, its plugins and QML modules, ICU, fontconfig/freetype, libpng, zlib libraries and `libopus.so.0`.

It intentionally does **not** bundle libraries that must match your desktop, GPU driver and system tools. A normal Nobara/Fedora KDE installation already has them:

- Mesa graphics stack: `libGL`, `libEGL`, `libGLX`, `libgbm`, `libdrm`
- Window system: `libwayland-*`, `libxkbcommon*`, `libxcb*`, `libX11*`
- Base desktop libraries: `glib2` (`libglib-2.0`, `libgthread-2.0`, `libpcre2-8`, `libffi`), `dbus-libs`, `systemd-libs`, `krb5-libs`
- `alsa-lib` (`libasound.so.2`) for USB haptics and the speaker
- For X11/XWayland: `libxcb-cursor` and `xcb-util-*` (normally installed with KDE / Qt 6)

A working Wayland or X11/XWayland session is required for the GUI.

## 2. Required runtime libraries for the bridge (source install)

When you run the bridge binaries directly (source install), these system libraries are used:

| Library | Package on Fedora / Nobara | Purpose |
|---|---|---|
| `libasound.so.2` | `alsa-lib` | USB haptics and controller speaker over raw ALSA |
| `libopus.so.0` | `opus` | Bluetooth controller speaker |
| `bluetoothctl` (optional) | `bluez` | Bluetooth idle power-off |

The AppImage bundles `libopus.so.0` and still uses the system `libasound.so.2`.

PipeWire with `pactl` is optional. The bridge uses it for the default-sink warning and to try to set the DualSense card profile to `pro-audio`.

## 3. Make the AppImage executable

```bash
chmod +x Enhanced-DualSense-Linux-x86_64.AppImage
```

The release file is already executable. Some download methods remove the executable bit; `chmod +x` restores it. Check with:

```bash
ls -l Enhanced-DualSense-Linux-x86_64.AppImage
```

The permissions must include `x` for your user (for example `-rwxr-xr-x`).

## 4. udev permissions

Linux gives normal users no direct HID access to the DualSense by default. The rule file `Linux/70-dualsense-bridge.rules` grants your user access to:

- Sony DualSense USB (`054c:0ce6`) and DualSense Edge (`054c:0df2`) hidraw devices
- DualSense and DualSense Edge over the Bluetooth HID bus
- `/dev/uinput` for touchpad mouse mode

### Install through the GUI or AppImage

Use the setup page **Install permissions** button, or:

```bash
./Enhanced-DualSense-Linux-x86_64.AppImage --install-udev
```

The helper copies `install-udev.sh` and the rule into a temporary folder and runs it with `pkexec`. `pkexec` asks for your administrator password in a desktop dialog. The AppImage calls `pkexec` with a clean environment so host tools use host libraries. The helper writes `/etc/udev/rules.d/70-dualsense-bridge.rules`, verifies it, reloads udev and triggers the hidraw and misc subsystems.

Start this command from your KDE desktop session. It needs a running polkit agent (KDE Plasma provides `polkit-kde-agent-1`).

### Install from the source tree

```bash
sudo install -m 0644 Linux/70-dualsense-bridge.rules /etc/udev/rules.d/70-dualsense-bridge.rules
sudo udevadm control --reload-rules
sudo udevadm trigger --subsystem-match=hidraw --subsystem-match=misc
```

The source installer `install_linux.sh` does the same steps with `sudo` unless you pass `--no-udev`.

### Apply the rule

Reconnect the controller after installing the rule. If `/dev/uinput` is still not accessible, log out and back in.

Check the installed rule:

```bash
cat /etc/udev/rules.d/70-dualsense-bridge.rules
```

The GUI and the hub report **Installed** only when this file exists and matches the bundled rule. If it already matches, the app does not ask for a password again.

## 5. USB controller setup

1. Connect the DualSense or DualSense Edge with a **data** USB cable.
2. Check that the controller is visible:

   ```bash
   ls -l /dev/hidraw*
   ```

   Your user needs read and write access to the DualSense hidraw node. The rule adds `uaccess` for the logged-in user.
3. Set the sound card profile to **Pro Audio**:
   - KDE: **System Settings → Sound → Configure → <DualSense card> → Profile: Pro Audio**
   - Command line: `pactl list cards short` then `pactl set-card-profile <card-name> pro-audio`
   
   The bridge also tries to set this profile automatically when it starts.
4. Start the AppImage or bridge.
5. Check the status:

   ```bash
   ./Enhanced-DualSense-Linux-x86_64.AppImage --status
   ```

   A working connection shows the controller as present with transport `USB` and the bridge in state `running`.

If automatic card detection picks the wrong card, set `DUALSENSE_ALSA_DEVICE=hw:2,0` (use your card and device numbers). A source install can list cards with:

```bash
enhanced-dualsense-usb --list-audio
```

## 6. Bluetooth setup

1. Pair the DualSense with your system:
   - KDE: **System Settings → Bluetooth → Add Device**, or
   - `bluetoothctl`: `power on`, `agent on`, `default-agent`, `scan on`, `pair <MAC>`, `trust <MAC>`, `connect <MAC>`.
2. Check that the mainline `hid-playstation` driver created a hidraw device and that your user can access it:

   ```bash
   ls -l /dev/hidraw*
   cat /sys/class/hidraw/hidraw*/device/uevent | grep -E 'HID_ID|HID_NAME'
   ```

3. Install the udev rule if you have not done so (section 4).
4. Start the AppImage or bridge. When no USB controller is present, the hub scans for a Bluetooth DualSense.
5. Bluetooth haptics and the controller speaker use output report `0x36`. This needs the mainline `hid-playstation` driver and a DualSense firmware that accepts `0x36` over Bluetooth. If haptics or audio do not work over Bluetooth, test with USB first.
6. The optional Bluetooth idle power-off feature uses `bluetoothctl` to disconnect the controller.

## 7. BeamNG mod installation

The BeamNG Lua mod is the original upstream mod. No game files are modified.

### Automatic installation

Use the AppImage option:

```bash
./Enhanced-DualSense-Linux-x86_64.AppImage --install-mod
```

Or click **Reinstall original mod** on the setup page.

The mod is copied to:

```text
~/.local/share/BeamNG/BeamNG.drive/current/mods/Enhanced_PS5_DualSense_Haptics_BeamNG_Mod.zip
```

The folder is created when it does not exist. The installer verifies the copy (same SHA-256 as the bundled ZIP, valid ZIP signature). If `XDG_DATA_HOME` is set, it uses that data folder instead of `~/.local/share`. Override the destination with `EDS_BEAMNG_MODS_DIR=/path/to/mods`.

The AppImage always uses the home folder of your real logged-in user. It does not install into `/root`, even when started through `sudo`.

### Manual or source installation

- After `./install_linux.sh`, the staged mod ZIP is at `~/.local/share/enhanced-dualsense/Enhanced_PS5_DualSense_Haptics_Linux_Mod.zip` (or in your `--prefix` folder).
- Copy that ZIP into the BeamNG mods folder above, or install it through BeamNG's Mod Manager.
- You can also zip the contents of `BeamNG-Mod/` yourself.

### BeamNG and Steam settings

1. Enable **Enhanced PS5 DualSense Haptics** in BeamNG's Mod Manager.
2. Disable BeamNG's native controller vibration in the game settings.
3. In Steam: **BeamNG.drive → Properties → Controller → Disable Steam Input**.
4. Open the mod settings in game with **O**, or **Pause → Mods → DualSense Haptics Settings**.
5. Do not run DSX, DS4Windows or another DualSense control tool at the same time.

## 8. Source installation (CLI, no GUI)

Requirements: `go` 1.23+, `gcc`, `alsa-lib`, `opus` (runtime). On Fedora/Nobara, `install_linux.sh` installs missing packages with `dnf`.

```bash
git clone <repository-url>
cd <repository-folder>
./install_linux.sh
```

Replace `<repository-url>` with the clone URL from the GitHub **Code** button, or unpack the source ZIP and run the script in that folder.

The script:

1. Installs `golang gcc alsa-lib opus` with `dnf` when needed.
2. Builds `enhanced-dualsense-usb`, `enhanced-dualsense-bluetooth` and `enhanced-dualsense-hub` into the install folder.
3. Copies the feel profile, launcher, `LICENSE`, `THIRD-PARTY-NOTICES.md` and `LINUX.md` to `~/.local/share/enhanced-dualsense`.
4. Stages the BeamNG mod ZIP in the same folder.
5. Installs `/etc/udev/rules.d/70-dualsense-bridge.rules` with `sudo` and reloads udev.
6. Creates command wrappers in `~/.local/bin`:
   - `enhanced-dualsense` — auto: USB first, then Bluetooth, with automatic reconnect
   - `enhanced-dualsense-usb` — force USB
   - `enhanced-dualsense-bluetooth` — force Bluetooth

Options:

```text
./install_linux.sh [--no-deps] [--no-udev] [--prefix DIR] [--bin-dir DIR]
```

| Option | Effect |
|---|---|
| `--no-deps` | Do not run `dnf`; use installed tools |
| `--no-udev` | Do not install the udev rule |
| `--prefix DIR` | Install folder (default: `~/.local/share/enhanced-dualsense`) |
| `--bin-dir DIR` | Command wrapper folder (default: `~/.local/bin`) |

Run the scripts as your normal user. The installer calls `sudo` only for the udev rule and udev reload.

After installation:

```bash
enhanced-dualsense                # auto: USB first, then Bluetooth
enhanced-dualsense-usb            # force USB
enhanced-dualsense-bluetooth      # force Bluetooth
```

## 9. Uninstallation

### AppImage

The AppImage itself needs no uninstallation: delete the file. Remove the other items separately:

```bash
# Remove the udev rule (sudo required)
sudo rm -f /etc/udev/rules.d/70-dualsense-bridge.rules
sudo udevadm control --reload-rules
sudo udevadm trigger --subsystem-match=hidraw --subsystem-match=misc
```

Then remove the BeamNG mod in BeamNG's Mod Manager, or delete the installed ZIP from the mods folder.

If the hub is still running, stop the bridge in the GUI with **Stop bridge**, or shut down the hub through its control socket. The hub exits on logout. See [`TROUBLESHOOTING.md`](TROUBLESHOOTING.md#stopping-the-background-hub) for the `shutdown` command.

Local config stays in `~/.config/enhanced-dualsense`. Delete that folder if you also want to remove saved GUI overrides and settings:

```bash
rm -rf ~/.config/enhanced-dualsense
```

### Source install

```bash
./uninstall_linux.sh                # removes bridge files, wrappers and the udev rule
./uninstall_linux.sh --keep-config  # keeps <prefix>/Config (feel profile, saved files)
```

Options:

```text
./uninstall_linux.sh [--prefix DIR] [--bin-dir DIR] [--keep-config]
```

The uninstaller stops bridge processes, removes the command wrappers, removes the udev rule with `sudo` and removes the install folder. It does **not** remove the BeamNG mod inside BeamNG; remove that in BeamNG's Mod Manager.

User configuration in `~/.config/enhanced-dualsense` is not removed by the uninstaller. Delete it manually if needed.

## 10. Updating

- **AppImage:** download the new AppImage and replace the old file. Your configuration in `~/.config/enhanced-dualsense` is kept.
- **Source install:** `git pull` (or unpack the new source ZIP) and run `./install_linux.sh` again.

The Windows auto-updater is not ported.
