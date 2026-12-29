import QtQuick

Item {
    id: root
    property var palette: ({ dark: true, surface: "#171c25", border: "#262e3d", text: "#e8ecf3", dim: "#93a0b4", accent: "#53a8ff", accentText: "#08131f", good: "#4ade80", warn: "#fbbf24", bad: "#f87171", track: "#2a3242", subtle: "#1a2029", inset: "#11151d", bg: "#0e1117", buttonHover: "#232b3a", dangerBorder: "#f87171", dangerHover: "#2a1a1d" })
    property bool checked: false
    property alias pressed: mouse.pressed
    signal toggled()

    implicitWidth: 42
    implicitHeight: 24

    Rectangle {
        id: track
        anchors.fill: parent
        radius: height / 2
        color: root.checked ? root.palette.accent : root.palette.track
        border.width: root.checked ? 0 : 1
        border.color: Qt.rgba(1, 1, 1, 0.12)
        Behavior on color { ColorAnimation { duration: 130 } }
    }

    Rectangle {
        id: knob
        width: 18
        height: 18
        radius: 9
        y: 3
        x: root.checked ? root.width - width - 3 : 3
        color: "#ffffff"
        scale: mouse.pressed ? 0.9 : 1.0
        Behavior on x { NumberAnimation { duration: 140; easing.type: Easing.OutCubic } }
        Behavior on scale { NumberAnimation { duration: 80 } }
    }

    MouseArea {
        id: mouse
        anchors.fill: parent
        cursorShape: Qt.PointingHandCursor
        onClicked: {
            root.checked = !root.checked
            root.toggled()
        }
    }
}
