import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

ApplicationWindow {
    id: root
    width: 1120
    height: 800
    minimumWidth: 880
    minimumHeight: 620
    visible: true
    title: "Enhanced DualSense Haptics"
    color: bg

    // ----- theme -----------------------------------------------------------
    readonly property bool dark: backend.darkTheme
    readonly property color bg: dark ? "#0e1117" : "#f1f3f7"
    readonly property color surface: dark ? "#171c25" : "#ffffff"
    readonly property color inset: dark ? "#11151d" : "#f6f8fb"
    readonly property color border: dark ? "#262e3d" : "#dce2ea"
    readonly property color text: dark ? "#e8ecf3" : "#18202c"
    readonly property color dim: dark ? "#93a0b4" : "#5d6878"
    readonly property color accent: dark ? "#53a8ff" : "#1f6feb"
    readonly property color accentText: dark ? "#08131f" : "#ffffff"
    readonly property color good: dark ? "#4ade80" : "#16a34a"
    readonly property color warn: dark ? "#fbbf24" : "#d97706"
    readonly property color bad: dark ? "#f87171" : "#dc2626"
    readonly property color track: dark ? "#2a3242" : "#d9e0ea"
    readonly property color subtle: dark ? Qt.rgba(1, 1, 1, 0.05) : Qt.rgba(0, 0, 0, 0.035)

    QtObject {
        id: theme
        readonly property bool dark: root.dark
        readonly property color bg: root.bg
        readonly property color surface: root.surface
        readonly property color inset: root.inset
        readonly property color border: root.border
        readonly property color text: root.text
        readonly property color dim: root.dim
        readonly property color accent: root.accent
        readonly property color accentText: root.accentText
        readonly property color good: root.good
        readonly property color warn: root.warn
        readonly property color bad: root.bad
        readonly property color track: root.track
        readonly property color subtle: root.subtle
        readonly property color buttonHover: root.dark ? "#232b3a" : "#eef2f8"
        readonly property color dangerBorder: Qt.rgba(root.bad.r, root.bad.g, root.bad.b, 0.45)
        readonly property color dangerHover: Qt.rgba(root.bad.r, root.bad.g, root.bad.b, root.dark ? 0.18 : 0.10)
    }

    // ----- backend state ---------------------------------------------------
    property var status: backend.status
    property var pending: ({})
    property bool setupOpen: false
    property bool wide: width >= 1020
    readonly property bool showSetup: backend.firstRun || setupOpen
    readonly property var bridge: (status && status.bridge) ? status.bridge : null
    readonly property var bsettings: (bridge && bridge.settings) ? bridge.settings : null
    readonly property string state: (status && status.state) ? status.state : "offline"
    readonly property var controller: (status && status.controller) ? status.controller : ({})
    readonly property bool beamLive: !!(bridge && bridge.beamng && bridge.beamng.telemetry_connected)
    readonly property bool overrideActive: !!(status && status.override_active)
    readonly property string logText: (status && status.log) ? status.log.slice(-7).join("\n") : ""
    readonly property var errors: (status && status.errors) ? status.errors : []

    onStatusChanged: syncControls()

    // ----- helpers ---------------------------------------------------------
    function res() {
        return (status && status.resources) ? status.resources : ({})
    }
    function fresh(key) {
        var t = pending[key]
        return t !== undefined && (Date.now() - t) < 1200
    }
    function mark(key) {
        pending[key] = Date.now()
    }
    function transportLabel() {
        if (controller && controller.present && controller.transport) return controller.transport
        if (status && status.transport) return status.transport
        return ""
    }
    function stateLabel() {
        switch (root.state) {
        case "running": return "Haptics active"
        case "starting": return "Starting…"
        case "reconnecting": return "Controller disconnected"
        case "stopped": return "Bridge stopped"
        case "error": return "Bridge error"
        case "offline": return "Backend offline"
        default: return "Waiting for controller"
        }
    }
    function stateColor() {
        switch (root.state) {
        case "running": return root.good
        case "starting": return root.accent
        case "reconnecting": return root.warn
        case "stopped": return root.dim
        case "error": return root.bad
        case "offline": return root.bad
        default: return root.warn
        }
    }

    function syncControls() {
        var s = root.bsettings
        if (!s) return
        var h = s.haptics || {}
        var t = s.adaptive_triggers || {}
        var l = s.lighting || {}
        if (!fresh("haptics_master")) ctlMaster.sync((h.master_percent || 0) > 0, h.master_percent || 0)
        if (!fresh("haptics_surface")) ctlSurface.sync((h.surface_percent || 0) > 0, h.surface_percent || 0)
        if (!fresh("haptics_impact")) ctlImpact.sync((h.impact_percent || 0) > 0, h.impact_percent || 0)
        if (!fresh("l2_brake")) ctlL2.sync((t.l2_brake_percent || 0) > 0, t.l2_brake_percent || 0)
        if (!fresh("abs")) ctlAbs.sync((t.abs_percent || 0) > 0, t.abs_percent || 0)
        if (!fresh("r2_throttle")) ctlR2.sync((t.r2_throttle_percent || 0) > 0, t.r2_throttle_percent || 0)
        if (!fresh("r2_effects")) ctlR2fx.sync((t.r2_effects_percent || 0) > 0, t.r2_effects_percent || 0)
        if (!fresh("lighting")) ctlLight.sync(l.enabled === true, (l.brightness_percent !== undefined) ? l.brightness_percent : 100)
    }

    function overrideMap() {
        function pct(ctl) { return ctl.checked ? Math.round(ctl.value) : 0 }
        return {
            "haptics_master_enabled": ctlMaster.checked, "haptics_master_percent": pct(ctlMaster),
            "haptics_surface_enabled": ctlSurface.checked, "haptics_surface_percent": pct(ctlSurface),
            "haptics_impact_enabled": ctlImpact.checked, "haptics_impact_percent": pct(ctlImpact),
            "l2_brake_enabled": ctlL2.checked, "l2_brake_percent": pct(ctlL2),
            "abs_enabled": ctlAbs.checked, "abs_percent": pct(ctlAbs),
            "r2_throttle_enabled": ctlR2.checked, "r2_throttle_percent": pct(ctlR2),
            "r2_effects_enabled": ctlR2fx.checked, "r2_effects_percent": pct(ctlR2fx),
            "lighting_enabled": ctlLight.checked, "lighting_brightness_percent": pct(ctlLight)
        }
    }

    function pushOverride(key) {
        mark(key)
        backend.setOverride(overrideMap())
    }

    function bridgeRows() {
        var rows = []
        var br = root.bridge
        var ctrl = root.controller || {}
        rows.push({ label: "Connection", value: root.stateLabel() + (root.transportLabel() ? " · " + root.transportLabel() : ""), color: root.stateColor() })
        rows.push({ label: "Controller", value: ctrl.present ? ((ctrl.product || "DualSense") + (ctrl.path ? "  " + ctrl.path : "")) : "Not detected", color: ctrl.present ? theme.text : theme.dim })
        var tele = (br && br.beamng) ? br.beamng : null
        rows.push({
            label: "BeamNG telemetry",
            value: tele ? (tele.telemetry_connected ? "Live · last packet " + tele.last_packet_age_ms + " ms ago" : "Bridge running · waiting for BeamNG telemetry") : "Waiting for the bridge",
            color: (tele && tele.telemetry_connected) ? root.good : theme.dim
        })
        if (br && br.triggers) {
            rows.push({ label: "Trigger output", value: "L2 mode " + br.triggers.l2_mode + " · R2 mode " + br.triggers.r2_mode, color: theme.text })
        }
        if (br && br.lighting) {
            var rgb = (br.lighting.rgb || [0, 0, 0]).map(function (x) { return ("0" + x.toString(16)).slice(-2) }).join("").toUpperCase()
            rows.push({ label: "Light bar", value: "LED " + (br.lighting.led_status || "-") + " · RGB " + rgb, color: theme.text })
        }
        if (br && br.speaker) {
            rows.push({ label: "Controller speaker", value: (br.speaker.enabled ? "Enabled" : "Muted") + " · volume " + br.speaker.volume + "%", color: theme.text })
        }
        return rows
    }

    function diagRows() {
        var rows = []
        var br = root.bridge
        var d = (br && br.diagnostics) ? br.diagnostics : null
        if (d) {
            rows.push({ label: "HID writes", value: String(d.hid_writes) + " (keep-alive " + d.hid_keepalive_writes + ")", color: theme.text })
            var q = (br.haptics && br.haptics.queue_frames !== undefined) ? br.haptics.queue_frames : null
            rows.push({ label: "Audio queue", value: d.audio_buffer_ms > 0 ? d.audio_buffer_ms.toFixed(1) + " ms buffered" : (q !== null ? q + " frames" : "-"), color: theme.text })
            rows.push({ label: "Bridge uptime", value: d.uptime_seconds + " s", color: theme.text })
        }
        var r = root.res()
        if (r.config_dir) rows.push({ label: "Config folder", value: r.config_dir, color: theme.dim })
        if (r.override_path) rows.push({ label: "Override file", value: r.override_path, color: theme.dim })
        rows.push({ label: "Hub", value: (root.status && root.status.kind === "hub") ? "version " + root.status.version + " · pid " + root.status.hub.pid : "not reachable", color: theme.text })
        return rows
    }

    // ----- header ----------------------------------------------------------
    ColumnLayout {
        anchors.fill: parent
        spacing: 0

        Rectangle {
            Layout.fillWidth: true
            implicitHeight: 66
            color: root.dark ? "#121722" : "#ffffff"

            Rectangle {
                anchors.bottom: parent.bottom
                width: parent.width
                height: 1
                color: root.border
            }

            RowLayout {
                anchors.fill: parent
                anchors.leftMargin: 20
                anchors.rightMargin: 20
                spacing: 10

                Image {
                    source: "qrc:/icons/enhanced-dualsense.png"
                    Layout.preferredWidth: 38
                    Layout.preferredHeight: 38
                    sourceSize: Qt.size(76, 76)
                    smooth: true
                }

                ColumnLayout {
                    spacing: 1
                    Layout.maximumWidth: root.wide ? 330 : 190
                    Text {
                        text: "Enhanced DualSense Haptics"
                        color: root.text
                        font.pixelSize: 17
                        font.weight: Font.DemiBold
                        elide: Text.ElideRight
                        Layout.fillWidth: true
                    }
                    Text {
                        text: root.controller.product ? root.controller.product : "BeamNG.drive haptic bridge"
                        color: root.dim
                        font.pixelSize: 11
                        elide: Text.ElideRight
                        Layout.fillWidth: true
                    }
                }

                Item { Layout.fillWidth: true }

                Rectangle {
                    implicitHeight: 32
                    implicitWidth: badgeRow.implicitWidth + 24
                    radius: 16
                    color: root.dark ? Qt.rgba(1, 1, 1, 0.06) : "#f2f5f9"
                    border.width: 1
                    border.color: root.border

                    RowLayout {
                        id: badgeRow
                        anchors.centerIn: parent
                        spacing: 8
                        Rectangle {
                            width: 8
                            height: 8
                            radius: 4
                            color: root.stateColor()
                            Behavior on color { ColorAnimation { duration: 200 } }
                            SequentialAnimation on opacity {
                                running: root.state === "waiting" || root.state === "reconnecting" || root.state === "starting" || root.state === "offline"
                                loops: Animation.Infinite
                                NumberAnimation { to: 0.3; duration: 700; easing.type: Easing.InOutSine }
                                NumberAnimation { to: 1.0; duration: 700; easing.type: Easing.InOutSine }
                            }
                        }
                        Text {
                            text: root.stateLabel() + (root.transportLabel() ? " · " + root.transportLabel() : "")
                            color: root.text
                            font.pixelSize: 12
                            font.weight: Font.Medium
                        }
                    }

                    MouseArea {
                        anchors.fill: parent
                        cursorShape: Qt.PointingHandCursor
                        onClicked: backend.refresh()
                    }
                }

                Rectangle {
                    visible: root.width >= 1020
                    implicitHeight: 32
                    implicitWidth: beamRow.implicitWidth + 24
                    radius: 16
                    color: root.dark ? Qt.rgba(1, 1, 1, 0.06) : "#f2f5f9"
                    border.width: 1
                    border.color: root.border

                    RowLayout {
                        id: beamRow
                        anchors.centerIn: parent
                        spacing: 7
                        Rectangle { width: 8; height: 8; radius: 4; color: root.beamLive ? root.good : root.dim }
                        Text {
                            text: root.beamLive ? "BeamNG live" : "BeamNG idle"
                            color: root.beamLive ? root.text : root.dim
                            font.pixelSize: 12
                        }
                    }
                }

                AppButton {
                    palette: theme
                    smallButton: true
                    text: (root.state === "stopped" || root.state === "offline") ? "Start bridge" : "Stop bridge"
                    primary: root.state === "stopped" || root.state === "offline"
                    danger: root.state !== "stopped" && root.state !== "offline"
                    onClicked: {
                        if (root.state === "stopped" || root.state === "offline") backend.startBridge()
                        else backend.stopBridge()
                    }
                }

                AppButton {
                    palette: theme
                    smallButton: true
                    text: (root.res().udev_installed && root.res().beamng_mod_installed) ? "Setup" : "Setup •"
                    onClicked: root.setupOpen = true
                }

                AppButton {
                    palette: theme
                    smallButton: true
                    text: root.dark ? "Light" : "Dark"
                    onClicked: backend.setThemeMode(root.dark ? "light" : "dark")
                }
            }
        }

        // ----- disconnect / error banner -----------------------------------
        Rectangle {
            Layout.fillWidth: true
            visible: root.state === "reconnecting" || root.state === "error" || root.state === "offline"
            implicitHeight: visible ? bannerRow.implicitHeight + 18 : 0
            color: (root.state === "error" || root.state === "offline")
                   ? Qt.rgba(root.bad.r, root.bad.g, root.bad.b, root.dark ? 0.16 : 0.10)
                   : Qt.rgba(root.warn.r, root.warn.g, root.warn.b, root.dark ? 0.14 : 0.12)

            RowLayout {
                id: bannerRow
                anchors.left: parent.left
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
                anchors.leftMargin: 20
                anchors.rightMargin: 20
                spacing: 10

                Rectangle {
                    width: 8
                    height: 8
                    radius: 4
                    color: (root.state === "error" || root.state === "offline") ? root.bad : root.warn
                }
                Text {
                    Layout.fillWidth: true
                    text: (root.status && root.status.state_detail) ? root.status.state_detail : backend.lastError
                    color: root.text
                    font.pixelSize: 12
                    wrapMode: Text.Wrap
                    maximumLineCount: 2
                    elide: Text.ElideRight
                }
                Text {
                    visible: root.state === "reconnecting"
                    text: "Reconnect over USB or Bluetooth"
                    color: root.dim
                    font.pixelSize: 11
                }
            }
        }

        // ----- main content ------------------------------------------------
        Flickable {
            id: flick
            Layout.fillWidth: true
            Layout.fillHeight: true
            clip: true
            contentWidth: width
            contentHeight: grid.implicitHeight + 40
            boundsBehavior: Flickable.StopAtBounds
            ScrollBar.vertical: ScrollBar { policy: ScrollBar.AsNeeded }

            GridLayout {
                id: grid
                x: 22
                y: 20
                width: flick.width - 44
                columns: root.wide ? 2 : 1
                columnSpacing: 16
                rowSpacing: 16

                // Haptics
                Card {
                    Layout.fillWidth: true
                    Layout.alignment: Qt.AlignTop
                    palette: theme
                    title: "Haptics"

                    EffectControl {
                        id: ctlMaster
                        Layout.fillWidth: true
                        palette: theme
                        title: "Master strength"
                        hint: "Overall haptic level"
                        onCheckedEdited: function (v) {
                            if (v && ctlMaster.value <= 0) ctlMaster.setValue(ctlMaster.lastValue > 0 ? ctlMaster.lastValue : 100)
                            root.pushOverride("haptics_master")
                        }
                        onValueEdited: function (v) { root.pushOverride("haptics_master") }
                    }
                    EffectControl {
                        id: ctlSurface
                        Layout.fillWidth: true
                        palette: theme
                        title: "Surface texture"
                        hint: "Road, grass, gravel and kerbs"
                        onCheckedEdited: function (v) {
                            if (v && ctlSurface.value <= 0) ctlSurface.setValue(ctlSurface.lastValue > 0 ? ctlSurface.lastValue : 100)
                            root.pushOverride("haptics_surface")
                        }
                        onValueEdited: function (v) { root.pushOverride("haptics_surface") }
                    }
                    EffectControl {
                        id: ctlImpact
                        Layout.fillWidth: true
                        palette: theme
                        title: "Impacts"
                        hint: "Crashes, bumps and landings"
                        onCheckedEdited: function (v) {
                            if (v && ctlImpact.value <= 0) ctlImpact.setValue(ctlImpact.lastValue > 0 ? ctlImpact.lastValue : 100)
                            root.pushOverride("haptics_impact")
                        }
                        onValueEdited: function (v) { root.pushOverride("haptics_impact") }
                    }
                }

                // Adaptive triggers
                Card {
                    Layout.fillWidth: true
                    Layout.alignment: Qt.AlignTop
                    palette: theme
                    title: "Adaptive triggers"

                    EffectControl {
                        id: ctlL2
                        Layout.fillWidth: true
                        palette: theme
                        title: "L2 brake"
                        hint: "Brake resistance and ABS pulses"
                        onCheckedEdited: function (v) {
                            if (v && ctlL2.value <= 0) ctlL2.setValue(ctlL2.lastValue > 0 ? ctlL2.lastValue : 100)
                            root.pushOverride("l2_brake")
                        }
                        onValueEdited: function (v) { root.pushOverride("l2_brake") }
                    }
                    EffectControl {
                        id: ctlAbs
                        Layout.fillWidth: true
                        palette: theme
                        title: "ABS feedback"
                        hint: "Trigger pulse strength under braking"
                        onCheckedEdited: function (v) {
                            if (v && ctlAbs.value <= 0) ctlAbs.setValue(ctlAbs.lastValue > 0 ? ctlAbs.lastValue : 100)
                            root.pushOverride("abs")
                        }
                        onValueEdited: function (v) { root.pushOverride("abs") }
                    }
                    EffectControl {
                        id: ctlR2
                        Layout.fillWidth: true
                        palette: theme
                        title: "R2 throttle"
                        hint: "Throttle resistance curve"
                        onCheckedEdited: function (v) {
                            if (v && ctlR2.value <= 0) ctlR2.setValue(ctlR2.lastValue > 0 ? ctlR2.lastValue : 100)
                            root.pushOverride("r2_throttle")
                        }
                        onValueEdited: function (v) { root.pushOverride("r2_throttle") }
                    }
                    EffectControl {
                        id: ctlR2fx
                        Layout.fillWidth: true
                        palette: theme
                        title: "R2 dynamic effects"
                        hint: "Wheelspin and jolt cues"
                        onCheckedEdited: function (v) {
                            if (v && ctlR2fx.value <= 0) ctlR2fx.setValue(ctlR2fx.lastValue > 0 ? ctlR2fx.lastValue : 100)
                            root.pushOverride("r2_effects")
                        }
                        onValueEdited: function (v) { root.pushOverride("r2_effects") }
                    }
                }

                // Bridge & BeamNG
                Card {
                    Layout.fillWidth: true
                    Layout.alignment: Qt.AlignTop
                    palette: theme
                    title: "Bridge & BeamNG"

                    ListView {
                        Layout.fillWidth: true
                        implicitHeight: contentHeight
                        interactive: false
                        spacing: 6
                        model: root.bridgeRows()
                        delegate: RowLayout {
                            width: ListView.view.width
                            spacing: 8
                            Text {
                                text: modelData.label
                                color: root.dim
                                font.pixelSize: 12
                                Layout.preferredWidth: 116
                                Layout.alignment: Qt.AlignTop
                            }
                            Text {
                                text: modelData.value
                                color: modelData.color ? modelData.color : theme.text
                                font.pixelSize: 12
                                wrapMode: Text.Wrap
                                Layout.fillWidth: true
                            }
                        }
                    }

                    Rectangle {
                        Layout.fillWidth: true
                        Layout.topMargin: 4
                        Layout.bottomMargin: 4
                        height: 1
                        color: root.border
                    }

                    RowLayout {
                        Layout.fillWidth: true
                        spacing: 10
                        ColumnLayout {
                            Layout.fillWidth: true
                            spacing: 2
                            Text {
                                text: "GUI override"
                                color: root.text
                                font.pixelSize: 13
                                font.weight: Font.Medium
                            }
                            Text {
                                Layout.fillWidth: true
                                wrapMode: Text.Wrap
                                text: root.overrideActive ? "Active — GUI values override the in-game mod settings for haptics, triggers and lighting." : "Off — following the BeamNG mod settings."
                                color: root.overrideActive ? root.accent : root.dim
                                font.pixelSize: 11
                            }
                        }
                        AppButton {
                            palette: theme
                            smallButton: true
                            text: "Follow BeamNG settings"
                            enabled: root.overrideActive
                            onClicked: {
                                root.pending = ({})
                                backend.clearOverride()
                            }
                        }
                    }
                }

                // Lighting + diagnostics
                Card {
                    Layout.fillWidth: true
                    Layout.alignment: Qt.AlignTop
                    palette: theme
                    title: "Lighting & diagnostics"

                    EffectControl {
                        id: ctlLight
                        Layout.fillWidth: true
                        palette: theme
                        title: "Light bar brightness"
                        hint: "RGB lighting driven by the mod"
                        from: 0
                        to: 100
                        onCheckedEdited: function (v) {
                            if (v && ctlLight.value <= 0) ctlLight.setValue(ctlLight.lastValue > 0 ? ctlLight.lastValue : 100)
                            root.pushOverride("lighting")
                        }
                        onValueEdited: function (v) { root.pushOverride("lighting") }
                    }

                    ListView {
                        Layout.fillWidth: true
                        implicitHeight: contentHeight
                        interactive: false
                        spacing: 6
                        model: root.diagRows()
                        delegate: RowLayout {
                            width: ListView.view.width
                            spacing: 8
                            Text {
                                text: modelData.label
                                color: root.dim
                                font.pixelSize: 12
                                Layout.preferredWidth: 116
                                Layout.alignment: Qt.AlignTop
                            }
                            Text {
                                text: modelData.value
                                color: modelData.color ? modelData.color : theme.text
                                font.pixelSize: 12
                                wrapMode: Text.Wrap
                                Layout.fillWidth: true
                            }
                        }
                    }

                    Text {
                        Layout.fillWidth: true
                        visible: root.errors.length > 0
                        text: root.errors.slice(-3).map(function (e) { return "• " + e }).join("\n")
                        color: root.bad
                        font.pixelSize: 11
                        wrapMode: Text.Wrap
                        lineHeight: 1.2
                    }

                    Rectangle {
                        Layout.fillWidth: true
                        implicitHeight: 92
                        radius: 8
                        color: root.inset
                        border.width: 1
                        border.color: root.border
                        clip: true

                        Flickable {
                            id: logFlick
                            anchors.fill: parent
                            anchors.margins: 8
                            clip: true
                            contentWidth: logLine.implicitWidth
                            contentHeight: logLine.implicitHeight
                            boundsBehavior: Flickable.StopAtBounds
                            interactive: contentHeight > height

                            Text {
                                id: logLine
                                text: root.logText.length > 0 ? root.logText : "No log lines yet."
                                color: root.dim
                                font.family: backend.monoFont.length > 0 ? backend.monoFont : "monospace"
                                font.pixelSize: 10
                                lineHeight: 1.2
                            }
                        }

                        onVisibleChanged: if (visible) logFlick.contentY = Math.max(0, logFlick.contentHeight - logFlick.height)
                    }

                    RowLayout {
                        Layout.fillWidth: true
                        spacing: 8
                        AppButton {
                            palette: theme
                            smallButton: true
                            text: "Copy diagnostics"
                            onClicked: backend.copyDiagnostics()
                        }
                        AppButton {
                            palette: theme
                            smallButton: true
                            text: "Refresh"
                            onClicked: backend.refresh()
                        }
                    }
                }

                Text {
                    Layout.columnSpan: grid.columns
                    Layout.fillWidth: true
                    Layout.topMargin: 2
                    horizontalAlignment: Text.AlignHCenter
                    wrapMode: Text.Wrap
                    text: "Closing this window does not stop haptics — the bridge keeps running in the background. Version " + backend.appVersion
                    color: root.dim
                    font.pixelSize: 11
                }
            }
        }
    }

    // ----- setup overlay ---------------------------------------------------
    SetupOverlay {
        id: setup
        palette: theme
        resources: root.res()
        isWelcome: backend.firstRun
        z: 50
        onClosed: {
            backend.completeFirstRun()
            root.setupOpen = false
        }
    }

    onShowSetupChanged: {
        if (showSetup) setup.open()
        else setup.close()
    }
    Component.onCompleted: {
        if (showSetup) setup.open()
    }

    // ----- toast -----------------------------------------------------------
    Rectangle {
        id: toastBox
        z: 100
        anchors.horizontalCenter: parent.horizontalCenter
        anchors.bottom: parent.bottom
        anchors.bottomMargin: 22
        width: toastLabel.implicitWidth + 36
        height: 36
        radius: 18
        color: root.dark ? "#2b3547" : "#1f2937"
        opacity: backend.toast.length > 0 ? 1 : 0
        visible: opacity > 0.01
        Behavior on opacity { NumberAnimation { duration: 180 } }

        Text {
            id: toastLabel
            anchors.centerIn: parent
            text: backend.toast
            color: "#ffffff"
            font.pixelSize: 12
        }
    }
}
