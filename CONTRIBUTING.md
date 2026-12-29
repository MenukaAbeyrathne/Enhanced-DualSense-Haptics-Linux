# Contributing

Thanks for helping to improve Enhanced DualSense Haptics for Linux. Bug reports, fixes, documentation and hardware test results are welcome.

Please be respectful and stay on topic. Do not post other people's private information, logs with personal paths or secrets.

## Project layout

| Path | Content |
|---|---|
| `Source/` | Go source for the USB bridge, Bluetooth bridge and hub |
| `Source/hub/` | Go supervisor, control socket and socket tests |
| `Source/tests/`, `Source/scripts/` | Automated Lua, UI, metadata and hub tests |
| `Linux/gui/` | Qt 6 / QML graphical interface |
| `Linux/appimage/` | `AppRun`, desktop entry and udev helper script |
| `Linux/70-dualsense-bridge.rules` | udev permissions rule |
| `BeamNG-Mod/` | Original BeamNG Lua mod and assets |
| `Config/` | Default feel profile |
| `docs/` | Screenshots and publishing notes |
| `INSTALL.md`, `BUILDING.md`, `TROUBLESHOOTING.md` | User and developer documentation |

The BeamNG Lua mod is the original upstream mod. Do not change it unless a protocol change is required. The haptic engine, mixer, trigger encoder and telemetry protocol are shared with the Windows project; keep them compatible.

## Development setup

Read [`BUILDING.md`](BUILDING.md) for full details.

- Go 1.23 or newer, gcc, `alsa-lib` and `opus` (runtime library) for the bridges.
- Qt 6.7 or newer for the GUI and AppImage.
- Python 3, Lua 5.4 runtime and Node.js 20 or newer for the test scripts.

## Run the tests before you open a pull request

From `Source/`:

```bash
go test ./...
go test -race ./...
go test -count=1 -tags usb .
go test -count=1 -tags bluetooth .
go vet ./...
go vet -tags usb .
go vet -tags bluetooth .
python3 -m unittest discover -s tests -p 'test_*.py'
python3 scripts/generate_compatibility.py --repo-root .. --check
python3 scripts/validate_update_safety.py --repo-root ..
python3 tests/run_lua_tests.py
node tests/ui_lifecycle.test.cjs
node tests/ui_settings_contract.test.cjs
```

Build the hub and run the hub integration test:

```bash
CGO_ENABLED=0 go build -o /tmp/enhanced-dualsense-hub ./hub
python3 scripts/test_hub_integration.py /tmp/enhanced-dualsense-hub
```

The Lua tests need `liblua5.4.so.0`. On Fedora/Nobara install `lua-libs`; on Debian/Ubuntu install `liblua5.4-0`.

## Hardware testing

Hardware results are very useful. No physical DualSense and no BeamNG.drive installation were available in the build environment, so on-controller effects are still unverified. If you have the hardware:

1. State the controller model (DualSense or DualSense Edge), firmware, connection type (USB or Bluetooth), Linux distribution, desktop and session type (Wayland or X11).
2. List the features you tested (haptics, triggers, lighting, speaker, touchpad, motion, mic mute, reconnect).
3. Report what passed, what failed and what was not tested.
4. Attach diagnostics from the GUI (**Copy diagnostics**) or `./Enhanced-DualSense-Linux-x86_64.AppImage --status`, with personal paths removed.

Do not claim that a feature works if you did not test it.

## Reporting bugs and requesting features

Use the GitHub issue templates:

- **Bug report** — include version, distribution, desktop, connection type, steps and diagnostics.
- **Feature request** — describe the problem, the proposed change and the area.

Read [`TROUBLESHOOTING.md`](TROUBLESHOOTING.md) first and search existing issues.

## Submitting a fix

1. Fork the repository and create a topic branch.
2. Keep the change focused. Do not mix formatting changes with functional changes.
3. Add or update tests when you change logic.
4. Update the documentation when setup, behaviour or options change.
5. Open a pull request and fill in the template, including the tests you ran.
6. Never add secrets, tokens, personal paths or private data.

CI runs the Go tests, vet, hub integration test, Lua/UI/metadata checks and a Qt GUI build. CI does not test physical hardware.
