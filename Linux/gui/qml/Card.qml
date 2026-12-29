import QtQuick
import QtQuick.Layouts

Rectangle {
    id: root
    property var palette: ({ dark: true, surface: "#171c25", border: "#262e3d", text: "#e8ecf3", dim: "#93a0b4", accent: "#53a8ff", accentText: "#08131f", good: "#4ade80", warn: "#fbbf24", bad: "#f87171", track: "#2a3242", subtle: "#1a2029", inset: "#11151d", bg: "#0e1117", buttonHover: "#232b3a", dangerBorder: "#f87171", dangerHover: "#2a1a1d" })
    property string title: ""
    default property alias content: body.data
    color: palette.surface
    radius: 14
    border.width: 1
    border.color: palette.border
    implicitHeight: inner.implicitHeight + 40

    ColumnLayout {
        id: inner
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.top: parent.top
        anchors.margins: 20
        spacing: 12

        Text {
            visible: root.title.length > 0
            text: root.title
            color: root.palette.text
            font.pixelSize: 15
            font.weight: Font.DemiBold
        }

        ColumnLayout {
            id: body
            Layout.fillWidth: true
            spacing: 6
        }
    }
}
