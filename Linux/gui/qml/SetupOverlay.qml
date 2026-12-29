import QtQuick
import QtQuick.Controls.Basic
import QtQuick.Layouts

Rectangle {
    id: overlay
    property var palette: ({ dark: true, surface: "#171c25", border: "#262e3d", text: "#e8ecf3", dim: "#93a0b4", accent: "#53a8ff", accentText: "#08131f", good: "#4ade80", warn: "#fbbf24", bad: "#f87171", track: "#2a3242", subtle: "#1a2029", inset: "#11151d", bg: "#0e1117", buttonHover: "#232b3a", dangerBorder: "#f87171", dangerHover: "#2a1a1d" })
    property bool isWelcome: true
    property var resources: ({})
    property bool installing: false
    signal closed()

    anchors.fill: parent
    color: Qt.rgba(0, 0, 0, palette.dark ? 0.58 : 0.36)
    opacity: 0
    visible: opacity > 0.01
    Behavior on opacity { NumberAnimation { duration: 170; easing.type: Easing.OutCubic } }

    function open() { opacity = 1 }
    function close() { opacity = 0 }

    // Block clicks to the main window while the setup page is open.
    MouseArea {
        anchors.fill: parent
        hoverEnabled: true
        preventStealing: true
    }

    Rectangle {
        id: panel
        width: Math.min(parent.width - 48, 680)
        implicitHeight: Math.min(parent.height - 40, col.implicitHeight + 44)
        anchors.centerIn: parent
        radius: 16
        color: palette && palette.surface ? palette.surface : "#171c25"
        border.width: 1
        border.color: palette && palette.border ? palette.border : "#262e3d"
        scale: 0.97 + 0.03 * overlay.opacity

        Flickable {
            id: flick
            anchors.fill: parent
            anchors.margins: 22
            clip: true
            contentWidth: width
            contentHeight: col.implicitHeight
            boundsBehavior: Flickable.StopAtBounds
            interactive: contentHeight > height
            ScrollBar.vertical: ScrollBar { policy: ScrollBar.AsNeeded }

            ColumnLayout {
                id: col
                width: flick.width - 6
                spacing: 12

                RowLayout {
                    Layout.fillWidth: true
                    spacing: 12
                    Image {
                        source: "qrc:/icons/enhanced-dualsense.png"
                        Layout.preferredWidth: 42
                        Layout.preferredHeight: 42
                        sourceSize: Qt.size(84, 84)
                    }
                    ColumnLayout {
                        spacing: 1
                        Text {
                            text: overlay.isWelcome ? "Welcome to Enhanced DualSense Haptics" : "Setup"
                            color: overlay.palette.text
                            font.pixelSize: 18
                            font.weight: Font.DemiBold
                        }
                        Text {
                            text: "A few quick steps before you drive. The haptic bridge runs without this window."
                            color: overlay.palette.dim
                            font.pixelSize: 12
                        }
                    }
                    Item { Layout.fillWidth: true }
                }

                // Step 1: udev permissions
                Rectangle {
                    Layout.fillWidth: true
                    implicitHeight: step1.implicitHeight + 24
                    radius: 10
                    color: overlay.palette.inset
                    border.width: 1
                    border.color: overlay.palette.border
                    ColumnLayout {
                        id: step1
                        anchors.left: parent.left
                        anchors.right: parent.right
                        anchors.top: parent.top
                        anchors.margins: 14
                        spacing: 6
                        RowLayout {
                            Layout.fillWidth: true
                            spacing: 8
                            Rectangle {
                                width: 20; height: 20; radius: 10; color: overlay.palette.accent
                                Text { anchors.centerIn: parent; text: "1"; color: overlay.palette.accentText; font.pixelSize: 11; font.weight: Font.Bold }
                            }
                            Text { text: "Controller permissions (udev)"; color: overlay.palette.text; font.pixelSize: 13; font.weight: Font.DemiBold; Layout.fillWidth: true }
                            Rectangle {
                                implicitWidth: permPill.implicitWidth + 16
                                implicitHeight: 22
                                radius: 11
                                color: overlay.palette.subtle
                                Text {
                                    id: permPill
                                    anchors.centerIn: parent
                                    text: overlay.resources.udev_installed ? "Installed" : "Not installed"
                                    color: overlay.resources.udev_installed ? overlay.palette.good : overlay.palette.warn
                                    font.pixelSize: 11
                                    font.weight: Font.Medium
                                }
                            }
                        }
                        Text {
                            Layout.fillWidth: true
                            wrapMode: Text.Wrap
                            text: "Installs the rule 70-dualsense-bridge.rules so the bridge can reach the DualSense over USB without root. Your administrator password is requested with pkexec."
                            color: overlay.palette.dim
                            font.pixelSize: 12
                        }
                        RowLayout {
                            spacing: 10
                            AppButton {
                                palette: overlay.palette
                                smallButton: true
                                text: overlay.resources.udev_installed ? "Permissions installed" : "Install permissions"
                                enabled: !overlay.resources.udev_installed && !backend.busy
                                onClicked: backend.installUdev()
                            }
                            Text {
                                visible: backend.busy
                                text: "Waiting for authorization…"
                                color: overlay.palette.dim
                                font.pixelSize: 11
                            }
                        }
                    }
                }

                // Step 2: original BeamNG mod
                Rectangle {
                    Layout.fillWidth: true
                    implicitHeight: step2.implicitHeight + 24
                    radius: 10
                    color: overlay.palette.inset
                    border.width: 1
                    border.color: overlay.palette.border
                    ColumnLayout {
                        id: step2
                        anchors.left: parent.left
                        anchors.right: parent.right
                        anchors.top: parent.top
                        anchors.margins: 14
                        spacing: 6
                        RowLayout {
                            Layout.fillWidth: true
                            spacing: 8
                            Rectangle {
                                width: 20; height: 20; radius: 10; color: overlay.palette.accent
                                Text { anchors.centerIn: parent; text: "2"; color: overlay.palette.accentText; font.pixelSize: 11; font.weight: Font.Bold }
                            }
                            Text { text: "BeamNG.drive mod (original Lua mod)"; color: overlay.palette.text; font.pixelSize: 13; font.weight: Font.DemiBold; Layout.fillWidth: true }
                            Rectangle {
                                implicitWidth: modPill.implicitWidth + 16
                                implicitHeight: 22
                                radius: 11
                                color: overlay.palette.subtle
                                Text {
                                    id: modPill
                                    anchors.centerIn: parent
                                    text: overlay.resources.beamng_mod_installed ? "Installed" : "Not installed"
                                    color: overlay.resources.beamng_mod_installed ? overlay.palette.good : overlay.palette.warn
                                    font.pixelSize: 11
                                    font.weight: Font.Medium
                                }
                            }
                        }
                        Text {
                            Layout.fillWidth: true
                            wrapMode: Text.Wrap
                            text: "Copies the original Enhanced PS5 DualSense Haptics mod into:\n" + (overlay.resources.beamng_mods_dir || backend.modsDir()) + "\nThe telemetry protocol is not changed."
                            color: overlay.palette.dim
                            font.pixelSize: 12
                        }
                        AppButton {
                            palette: overlay.palette
                            smallButton: true
                            text: overlay.resources.beamng_mod_installed ? "Reinstall original mod" : "Install original mod"
                            onClicked: backend.installMod()
                        }
                    }
                }

                // Step 3: usage notes
                Rectangle {
                    Layout.fillWidth: true
                    implicitHeight: step3.implicitHeight + 24
                    radius: 10
                    color: overlay.palette.inset
                    border.width: 1
                    border.color: overlay.palette.border
                    ColumnLayout {
                        id: step3
                        anchors.left: parent.left
                        anchors.right: parent.right
                        anchors.top: parent.top
                        anchors.margins: 14
                        spacing: 6
                        RowLayout {
                            Layout.fillWidth: true
                            spacing: 8
                            Rectangle {
                                width: 20; height: 20; radius: 10; color: overlay.palette.accent
                                Text { anchors.centerIn: parent; text: "3"; color: overlay.palette.accentText; font.pixelSize: 11; font.weight: Font.Bold }
                            }
                            Text { text: "Driving with haptics"; color: overlay.palette.text; font.pixelSize: 13; font.weight: Font.DemiBold; Layout.fillWidth: true }
                        }
                        Text {
                            Layout.fillWidth: true
                            wrapMode: Text.Wrap
                            text: "• Use only this DualSense haptics mod. Do not add a second haptics mod.\n• The GUI sliders and switches override the in-game mod values for haptics, triggers and lighting. Use “Follow BeamNG settings” on the main page to return control to the mod.\n• USB gives the full haptic range. Bluetooth uses the same mixer with the Bluetooth link budget.\n• On USB the bridge selects the DualSense Pro Audio profile (4 channels) automatically through PipeWire or PulseAudio."
                            color: overlay.palette.dim
                            font.pixelSize: 12
                            lineHeight: 1.15
                        }
                        Text {
                            Layout.fillWidth: true
                            wrapMode: Text.Wrap
                            text: "Config folder: " + (overlay.resources.config_dir || "")
                            color: overlay.palette.dim
                            font.pixelSize: 11
                        }
                    }
                }

                RowLayout {
                    Layout.fillWidth: true
                    Layout.topMargin: 4
                    spacing: 10
                    Text {
                        Layout.fillWidth: true
                        wrapMode: Text.Wrap
                        text: "You can reopen this page from Setup at any time."
                        color: overlay.palette.dim
                        font.pixelSize: 11
                    }
                    AppButton {
                        palette: overlay.palette
                        primary: true
                        text: overlay.isWelcome ? "Continue" : "Close"
                        onClicked: overlay.closed()
                    }
                }
            }
        }
    }
}
