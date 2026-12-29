import QtQuick

Rectangle {
    id: root
    property var palette: ({ dark: true, surface: "#171c25", border: "#262e3d", text: "#e8ecf3", dim: "#93a0b4", accent: "#53a8ff", accentText: "#08131f", good: "#4ade80", warn: "#fbbf24", bad: "#f87171", track: "#2a3242", subtle: "#1a2029", inset: "#11151d", bg: "#0e1117", buttonHover: "#232b3a", dangerBorder: "#f87171", dangerHover: "#2a1a1d" })
    property string text: ""
    property bool primary: false
    property bool danger: false
    property bool smallButton: false
    property bool enabled: true
    property alias pressed: mouse.pressed
    signal clicked()

    opacity: enabled ? 1.0 : 0.45
    implicitHeight: smallButton ? 30 : 36
    implicitWidth: Math.max(label.implicitWidth + (smallButton ? 24 : 32), 56)
    radius: 9
    border.width: 1
    border.color: primary ? "transparent" : (danger ? palette.dangerBorder : palette.border)
    color: {
        if (primary) return mouse.containsMouse && enabled ? Qt.lighter(palette.accent, 1.12) : palette.accent
        if (danger) return mouse.containsMouse && enabled ? palette.dangerHover : "transparent"
        return mouse.containsMouse && enabled ? palette.buttonHover : palette.surface
    }
    scale: mouse.pressed ? 0.97 : 1.0
    Behavior on scale { NumberAnimation { duration: 70 } }
    Behavior on color { ColorAnimation { duration: 110 } }

    Text {
        id: label
        anchors.centerIn: parent
        text: root.text
        color: root.primary ? root.palette.accentText : (root.danger ? root.palette.bad : root.palette.text)
        font.pixelSize: root.smallButton ? 12 : 13
        font.weight: Font.Medium
    }

    MouseArea {
        id: mouse
        anchors.fill: parent
        hoverEnabled: true
        cursorShape: root.enabled ? Qt.PointingHandCursor : Qt.ArrowCursor
        onClicked: if (root.enabled) root.clicked()
    }
}
