# Third-party notices

Enhanced PS5 DualSense Haptics for Linux

Based on **Enhanced PS5 DualSense Haptics Bridge** by Ragnarok179
(https://github.com/ragnarok179/Enhanced-PS5-DualSense-Haptics-Bridge).
Original integration author: Ragnarok179.

## Native Linux port references

### pydualsense / pydualsensex
https://github.com/flok/pydualsense (MIT License)
https://github.com/ASOwnerYT/pydualsensex
Used as Linux DualSense HID and udev rule references for the native Linux port. No source file is redistributed.

### Linux DualSense audio transport research
https://github.com/awalol/DS5Dongle
https://github.com/XephyLon/dualsense-bt-haptics
https://github.com/GeorgLegato/LinuxAudio4Dualsense5
https://github.com/torvalds/linux/blob/master/drivers/hid/hid-playstation.c (GPL-2.0-or-later, reference only)
Used to confirm the Linux ALSA 4-channel channel map (channels 2/3 = haptic actuators, channel 1 = speaker) and that Bluetooth output report 0x36 can be written through /dev/hidraw. No source code is redistributed.

### ALSA and Opus
libasound (LGPL-2.1) is loaded at runtime through `dlopen` from the system on Linux; it is not bundled. libopus (BSD-3-Clause) is loaded through `dlopen`; the source installer uses the system `libopus.so.0`, and the AppImage bundles `libopus.so.0` for the Bluetooth speaker path.

### Qt 6 / QML and ICU (AppImage only)
The optional graphical interface uses Qt 6 (Core, Gui, Qml, Quick, Quick Controls 2, Wayland/XCB platform plugins; LGPL-3.0 / GPL-3.0 with the Qt Company's LGPL obligations, see https://www.qt.io/licensing) and the ICU libraries (Unicode License) that the official Qt build requires. The AppImage redistributes these unmodified shared libraries so the GUI runs without a system Qt installation; the corresponding license texts are available from the Qt and ICU projects. The AppImage build script is in `Source/scripts/build_appimage.sh`. The Qt sources are not modified. Qt is not used by the Go bridge or hub.

## SAxense
https://github.com/egormanga/SAxense
License: Mozilla Public License 2.0.
Public DualSense wireless audio-haptics research was used as a protocol reference for the signed stereo haptic payload and packet timing. No SAxense source is redistributed.

## Gamepad-Core / Dualsense-Multiplatform
https://github.com/rafaelvaloto/Dualsense-Multiplatform
License: MIT, Copyright (c) 2026 rafaelvaloto.
Used as a reference for DualSense state handling and output-report construction. No source file from the project is redistributed.

## Gamepad-Core-Tests
https://github.com/rafaelvaloto/Gamepad-Core-Tests
License: MIT, Copyright (c) 2026 rafaelvaloto.
Commit reviewed: 7a536ee95dcb49755f83767dcdc189bdf76a4fdd.
Used as a Windows output-report behavior reference. No source file from the project is redistributed.

## SDL
https://github.com/libsdl-org/SDL
License: zlib.
Used as a protocol reference for coalesced DualSense output and independent trigger validity bits. No SDL source or binary is redistributed.

## Linux hid-playstation
https://github.com/torvalds/linux/blob/master/drivers/hid/hid-playstation.c
License: GPL-2.0-or-later reference only.
Used to verify DualSense output validity flags and lightbar behavior. No Linux kernel source is redistributed.

## DS5Dongle
https://github.com/awalol/DS5Dongle
Protocol reference only. The referenced `audio.cpp` source declares Mozilla Public License 2.0.
Used to verify the Bluetooth report `0x36` layout, SetStateData block, haptic payload, counters and wireless state. No DS5Dongle source is redistributed.

## BeamNG FFmpeg runtime interoperability

The Bluetooth controller-speaker path on Windows can dynamically load the FFmpeg libraries already installed by the user's own BeamNG copy (`Bin64/VideoStream/avcodec-62.dll` and `avutil-60.dll`) to encode locally decoded BeamNG collision PCM as Opus.

The project does **not** redistribute BeamNG audio assets or BeamNG's FFmpeg binaries. Those files remain part of the user's local BeamNG installation.

## Development and test tools (not redistributed)

Go, gcc, GNU Make, Qt build tools, `appimagetool`, the AppImage type 2 runtime, `mksquashfs`, `patchelf`, Python, Node.js, the Lua 5.4 runtime and the DejaVu Sans fonts are used only for building and testing. They are not part of the source repository or the AppImage runtime payload. DejaVu Sans was used only to render documentation screenshots and is not bundled with the application.

## License texts

- MIT License: see [`LICENSE`](LICENSE) for this project.
- Qt: https://www.qt.io/licensing (LGPL-3.0 / GPL-3.0)
- ICU: https://github.com/unicode-org/icu/blob/main/LICENSE (Unicode License)
- libopus: https://www.opus-codec.org/license/ (BSD-3-Clause)
- libasound (ALSA): https://www.alsa-project.org/wiki/ALSA_Library_API (LGPL-2.1)
