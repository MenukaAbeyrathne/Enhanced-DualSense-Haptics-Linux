import QtQuick
import QtQuick.Controls.Basic
import QtQuick.Layouts

Item {
    id: root
    property var palette: ({ dark: true, surface: "#171c25", border: "#262e3d", text: "#e8ecf3", dim: "#93a0b4", accent: "#53a8ff", accentText: "#08131f", good: "#4ade80", warn: "#fbbf24", bad: "#f87171", track: "#2a3242", subtle: "#1a2029", inset: "#11151d", bg: "#0e1117", buttonHover: "#232b3a", dangerBorder: "#f87171", dangerHover: "#2a1a1d" })
    property string title: ""
    property string hint: ""
    property real from: 0
    property real to: 200
    property int step: 1
    property bool checked: true
    property real value: 100
    property real lastValue: 100
    signal checkedEdited(bool v)
    signal valueEdited(real v)

    implicitHeight: 68

    function sync(enabled, v) {
        if (toggle.pressed || slider.pressed) return
        checked = enabled
        toggle.checked = enabled
        value = v
        slider.value = v
        if (v > 0) lastValue = v
    }

    function setValue(v) {
        value = v
        lastValue = v
        slider.value = v
    }

    function setChecked(c) {
        checked = c
        toggle.checked = c
    }

    ColumnLayout {
        anchors.fill: parent
        spacing: 0

        RowLayout {
            Layout.fillWidth: true
            spacing: 10

            Text {
                text: root.title
                color: root.checked ? root.palette.text : root.palette.dim
                font.pixelSize: 13
                font.weight: Font.Medium
                Layout.alignment: Qt.AlignVCenter
                Behavior on color { ColorAnimation { duration: 120 } }
            }

            Text {
                visible: root.hint.length > 0
                text: root.hint
                color: root.palette.dim
                font.pixelSize: 11
                elide: Text.ElideRight
                Layout.fillWidth: true
                Layout.alignment: Qt.AlignVCenter
            }

            Item {
                visible: root.hint.length === 0
                Layout.fillWidth: true
            }

            Rectangle {
                implicitWidth: 50
                implicitHeight: 22
                radius: 11
                color: root.palette.subtle
                Text {
                    anchors.centerIn: parent
                    text: Math.round(slider.value) + "%"
                    color: root.checked ? root.palette.accent : root.palette.dim
                    font.pixelSize: 11
                    font.weight: Font.DemiBold
                }
            }

            ToggleSwitch {
                id: toggle
                palette: root.palette
                checked: root.checked
                Layout.alignment: Qt.AlignVCenter
                onToggled: {
                    root.checked = checked
                    root.checkedEdited(checked)
                }
            }
        }

        Slider {
            id: slider
            Layout.fillWidth: true
            Layout.preferredHeight: 30
            from: root.from
            to: root.to
            stepSize: root.step
            value: root.value
            enabled: root.checked

            onMoved: {
                root.value = value
                root.lastValue = value
                root.valueEdited(value)
            }

            background: Rectangle {
                x: slider.leftPadding
                y: slider.topPadding + slider.availableHeight / 2 - height / 2
                implicitWidth: 200
                implicitHeight: 6
                width: slider.availableWidth
                height: 6
                radius: 3
                color: root.palette.track

                Rectangle {
                    width: Math.max(0, slider.visualPosition * parent.width)
                    height: parent.height
                    radius: 3
                    color: root.checked ? root.palette.accent : root.palette.dim
                    opacity: root.checked ? 1.0 : 0.45
                    Behavior on width { NumberAnimation { duration: 50; easing.type: Easing.OutCubic } }
                    Behavior on color { ColorAnimation { duration: 120 } }
                }
            }

            handle: Rectangle {
                x: slider.leftPadding + slider.visualPosition * (slider.availableWidth - width)
                y: slider.topPadding + slider.availableHeight / 2 - height / 2
                implicitWidth: 18
                implicitHeight: 18
                width: 18
                height: 18
                radius: 9
                color: root.checked ? root.palette.surface : root.palette.dim
                border.width: slider.pressed ? 3 : 2
                border.color: root.checked ? root.palette.accent : root.palette.track
                Behavior on border.width { NumberAnimation { duration: 90 } }
            }
        }
    }
}
