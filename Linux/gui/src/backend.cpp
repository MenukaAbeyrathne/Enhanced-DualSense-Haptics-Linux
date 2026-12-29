#include "backend.h"

#include <QClipboard>
#include <QCoreApplication>
#include <QCryptographicHash>
#include <QDateTime>
#include <QDesktopServices>
#include <QDir>
#include <QEvent>
#include <QFile>
#include <QFileInfo>
#include <QFontDatabase>
#include <QGuiApplication>
#include <QImage>
#include <QJsonArray>
#include <QJsonDocument>
#include <QLocalSocket>
#include <QPalette>
#include <QProcessEnvironment>
#include <QQuickWindow>
#include <QStandardPaths>
#include <QStyleHints>
#include <QUrl>

#include <pwd.h>
#include <unistd.h>

namespace {
const char *kDefaultUdevRule = "/etc/udev/rules.d/70-dualsense-bridge.rules";

QString homeFromPasswd(const QString &name) {
    if (name.isEmpty() || name == QLatin1String("root")) return QString();
    if (struct passwd *pw = getpwnam(name.toLocal8Bit().constData())) {
        const QString h = QString::fromLocal8Bit(pw->pw_dir);
        if (!h.isEmpty() && h != QLatin1String("/root")) return h;
    }
    return QString();
}

QString homeFromUid(uint uid) {
    if (struct passwd *pw = getpwuid(static_cast<uid_t>(uid))) {
        const QString h = QString::fromLocal8Bit(pw->pw_dir);
        if (!h.isEmpty() && h != QLatin1String("/root")) return h;
    }
    return QString();
}

// Home folder of the real (normal) user. When the app is started through
// sudo, doas or pkexec, the invoking user's home is used. /root is never used.
QString effectiveUserHome() {
    if (const QString h = homeFromPasswd(qEnvironmentVariable("SUDO_USER")); !h.isEmpty()) return h;
    if (const QString h = homeFromPasswd(qEnvironmentVariable("DOAS_USER")); !h.isEmpty()) return h;
    bool ok = false;
    const uint pkUid = qEnvironmentVariable("PKEXEC_UID").toUInt(&ok);
    if (ok) {
        if (const QString h = homeFromUid(pkUid); !h.isEmpty()) return h;
    }
    if (const QString h = homeFromPasswd(qEnvironmentVariable("LOGNAME")); !h.isEmpty()) return h;
    if (geteuid() == 0) return QString();
    const QString h = QDir::homePath();
    return h == QLatin1String("/root") ? QString() : h;
}

bool isZipFile(const QString &path) {
    QFile f(path);
    if (!f.open(QIODevice::ReadOnly)) return false;
    const QByteArray head = f.read(4);
    return head.size() >= 2 && head.startsWith("PK");
}

QByteArray lastLines(const QString &text, int maxLines = 2) {
    QStringList lines;
    for (const QString &raw : text.split('\n')) {
        const QString line = raw.trimmed();
        if (!line.isEmpty()) lines.append(line);
    }
    while (lines.size() > maxLines) lines.removeFirst();
    return lines.join(" | ").toUtf8();
}

// Environment for host authorization tools (pkexec). Only session variables
// that the polkit agent needs are passed; no AppImage/Qt library path leaks.
QProcessEnvironment sanitizedPrivilegedEnv() {
    const QProcessEnvironment cur = QProcessEnvironment::systemEnvironment();
    QProcessEnvironment env;
    static const char *const keep[] = {
        "DISPLAY", "WAYLAND_DISPLAY", "XAUTHORITY", "XDG_RUNTIME_DIR",
        "DBUS_SESSION_BUS_ADDRESS", "XDG_CURRENT_DESKTOP", "XDG_SESSION_TYPE",
        "XDG_SESSION_DESKTOP", "LANG", "LC_ALL", "LC_CTYPE", "LC_MESSAGES", "LANGUAGE",
    };
    for (const char *key : keep) {
        const QString k = QString::fromLatin1(key);
        if (cur.contains(k) && !cur.value(k).isEmpty()) env.insert(k, cur.value(k));
    }
    // PATH without the AppImage / mount folders.
    const QString appDir = qEnvironmentVariable("EDS_APPDIR");
    const QString guiDir = QCoreApplication::applicationDirPath();
    QStringList dirs;
    const QStringList parts = cur.value(QStringLiteral("PATH")).split(':', Qt::SkipEmptyParts);
    for (const QString &p : parts) {
        if (p.contains(QLatin1String("/.mount_")) || p.contains(QLatin1String("appimage"))) continue;
        if (!appDir.isEmpty() && (p == appDir || p.startsWith(appDir + "/"))) continue;
        if (!guiDir.isEmpty() && (p == guiDir || p.startsWith(guiDir + "/"))) continue;
        dirs.append(p);
    }
    if (dirs.isEmpty()) dirs << "/usr/local/sbin" << "/usr/local/bin" << "/usr/sbin" << "/usr/bin" << "/sbin" << "/bin";
    env.insert(QStringLiteral("PATH"), dirs.join(':'));
    return env;
}

void logLine(const QString &text) {
    fprintf(stdout, "[gui] %s\n", qPrintable(text));
    fflush(stdout);
}
} // namespace


Backend::Backend(QObject *parent) : QObject(parent) {
    m_resourceDir = qEnvironmentVariable("EDS_RESOURCE_DIR");
    if (m_resourceDir.isEmpty() || !QDir(m_resourceDir).exists()) {
        const QString appDir = QCoreApplication::applicationDirPath();
        const QStringList candidates = {
            appDir + "/../share/enhanced-dualsense",
            appDir + "/Resources",
            appDir,
        };
        for (const QString &c : candidates) {
            const QDir d(c);
            if (d.exists() && (QFile::exists(c + "/Enhanced_PS5_DualSense_Haptics_BeamNG_Mod.zip") || QDir(c + "/scripts").exists())) {
                m_resourceDir = d.canonicalPath();
                break;
            }
        }
        if (m_resourceDir.isEmpty()) {
            m_resourceDir = QDir(appDir + "/../share/enhanced-dualsense").canonicalPath();
        }
    }

    m_configDir = qEnvironmentVariable("EDS_CONFIG_DIR");
    if (m_configDir.isEmpty()) {
        const QString xdg = qEnvironmentVariable("XDG_CONFIG_HOME");
        m_configDir = xdg.isEmpty() ? QDir::homePath() + "/.config/enhanced-dualsense" : xdg + "/enhanced-dualsense";
    }
    QDir().mkpath(m_configDir);

    m_hubBin = qEnvironmentVariable("EDS_HUB_BIN");
    if (m_hubBin.isEmpty()) {
        m_hubBin = QCoreApplication::applicationDirPath() + "/enhanced-dualsense-hub";
    }

    m_socketPath = qEnvironmentVariable("EDS_CONTROL_SOCKET");
    if (m_socketPath.isEmpty()) {
        const QString runtime = qEnvironmentVariable("XDG_RUNTIME_DIR");
        m_socketPath = runtime.isEmpty()
            ? QString("/tmp/enhanced-dualsense-%1/control.sock").arg(static_cast<qulonglong>(getuid()))
            : runtime + "/enhanced-dualsense/control.sock";
    }

    m_settings = new QSettings(m_configDir + "/gui.ini", QSettings::IniFormat, this);
    m_themeMode = m_settings->value("theme", "system").toString();
    if (m_themeMode != "system" && m_themeMode != "dark" && m_themeMode != "light") {
        m_themeMode = "system";
    }
    m_firstRun = !QFile::exists(m_configDir + "/setup_complete");

    m_udevRulePath = qEnvironmentVariable("EDS_UDEV_RULE_PATH");
    if (m_udevRulePath.isEmpty()) m_udevRulePath = QString::fromLatin1(kDefaultUdevRule);
    m_udevRuleDefault = (m_udevRulePath == QString::fromLatin1(kDefaultUdevRule)) ? 1 : 0;
    m_monoFont = QFontDatabase::systemFont(QFontDatabase::FixedFont).family();

    m_pollTimer = new QTimer(this);
    m_pollTimer->setInterval(400);
    connect(m_pollTimer, &QTimer::timeout, this, &Backend::poll);
    m_pollTimer->start();

    updateDarkTheme();
#if QT_VERSION >= QT_VERSION_CHECK(6, 5, 0)
    connect(QGuiApplication::styleHints(), &QStyleHints::colorSchemeChanged, this, [this]() {
        if (m_themeMode == "system") updateDarkTheme();
    });
#else
    qGuiApp->installEventFilter(this);
#endif
    QTimer::singleShot(0, this, &Backend::poll);
}

bool Backend::eventFilter(QObject *watched, QEvent *event) {
    if (watched == qGuiApp && event->type() == QEvent::ApplicationPaletteChange &&
        m_themeMode == "system") {
        updateDarkTheme();
    }
    return QObject::eventFilter(watched, event);
}

QVariantMap Backend::status() const {
    return m_status.toVariantMap();
}

QString Backend::modsDir() const {
    const QString env = qEnvironmentVariable("EDS_BEAMNG_MODS_DIR");
    if (!env.isEmpty()) return env;
    const QString home = effectiveUserHome();
    if (home.isEmpty()) return QString();
    return home + "/.local/share/BeamNG/BeamNG.drive/current/mods";
}

QString Backend::findModZip() const {
    const QStringList candidates = {
        m_resourceDir + "/Enhanced_PS5_DualSense_Haptics_BeamNG_Mod.zip",
        m_resourceDir + "/Enhanced_PS5_DualSense_Haptics_Mod.zip",
    };
    for (const QString &c : candidates) {
        if (QFile::exists(c)) return c;
    }
    const QStringList zips = QDir(m_resourceDir).entryList({"*.zip"}, QDir::Files);
    if (!zips.isEmpty()) return m_resourceDir + "/" + zips.first();
    return QString();
}

bool Backend::udevInstalled() const {
    QFile rule(m_udevRulePath);
    if (!rule.exists()) return false;
    QFile src(m_resourceDir + "/scripts/70-dualsense-bridge.rules");
    if (src.exists() && src.open(QIODevice::ReadOnly) && rule.open(QIODevice::ReadOnly)) {
        return rule.readAll() == src.readAll();
    }
    return true;
}

bool Backend::modInstalled() const {
    const QString dir = modsDir();
    if (dir.isEmpty()) return false;
    const QStringList zips = QDir(dir).entryList({"*.zip"}, QDir::Files);
    for (const QString &z : zips) {
        const QString lower = z.toLower();
        if (lower.contains("dualsense") && lower.contains("enhanced")) {
            return isZipFile(dir + "/" + z);
        }
    }
    return false;
}

QJsonObject Backend::offlineStatus(const QString &reason) const {
    QJsonObject st;
    st["kind"] = "offline";
    st["state"] = "offline";
    st["state_detail"] = reason.isEmpty() ? QStringLiteral("Backend not reachable") : reason;
    st["version"] = "";
    st["transport"] = "";
    st["user_stopped"] = false;
    st["bridge"] = QJsonValue::Null;
    st["override_active"] = QFile::exists(m_configDir + "/gui_override.json");
    st["controller"] = QJsonObject{
        {"present", false}, {"transport", ""}, {"product", ""}, {"path", ""}, {"product_id", ""},
    };
    QJsonArray errors;
    errors.append("Hub control socket not reachable: " + m_socketPath);
    st["errors"] = errors;
    st["log"] = QJsonArray{};
    st["resources"] = QJsonObject{
        {"resource_dir", m_resourceDir},
        {"config_dir", m_configDir},
        {"override_path", m_configDir + "/gui_override.json"},
        {"mod_zip", findModZip()},
        {"udev_rule", m_udevRulePath},
        {"udev_installed", udevInstalled()},
        {"beamng_mods_dir", modsDir()},
        {"beamng_mod_installed", modInstalled()},
    };
    st["hub"] = QJsonObject{{"pid", 0}, {"socket", m_socketPath},
                              {"bridge_socket", QFileInfo(m_socketPath).absolutePath() + "/bridge.sock"},
                              {"log_file", ""}};
    return st;
}

void Backend::callHub(const QString &cmd, const QJsonObject &extra,
                      std::function<void(bool, const QJsonObject &)> cb) {
    auto *sock = new QLocalSocket(this);
    auto *timer = new QTimer(sock);
    timer->setSingleShot(true);
    timer->setInterval(1800);
    auto buffer = std::make_shared<QByteArray>();
    auto finished = std::make_shared<bool>(false);

    auto finish = [sock, timer, finished, cb](bool ok, const QJsonObject &obj) {
        if (*finished) return;
        *finished = true;
        timer->stop();
        sock->abort();
        sock->deleteLater();
        if (cb) cb(ok, obj);
    };

    connect(timer, &QTimer::timeout, sock, [finish]() {
        finish(false, QJsonObject{{"error", "Backend request timed out"}});
    });
    connect(sock, &QLocalSocket::connected, sock, [this, sock, cmd, extra]() {
        QJsonObject req = extra;
        req["cmd"] = cmd;
        req["id"] = QString::number(++m_reqId);
        sock->write(QJsonDocument(req).toJson(QJsonDocument::Compact) + "\n");
        sock->flush();
    });
    connect(sock, &QLocalSocket::readyRead, sock, [sock, buffer, finish]() {
        buffer->append(sock->readAll());
        const int idx = buffer->indexOf('\n');
        if (idx < 0) return;
        const QJsonDocument doc = QJsonDocument::fromJson(buffer->left(idx));
        finish(doc.isObject(), doc.object());
    });
    connect(sock, &QLocalSocket::errorOccurred, sock, [finish](QLocalSocket::LocalSocketError) {
        finish(false, QJsonObject{{"error", "Backend not reachable"}});
    });
    connect(sock, &QLocalSocket::disconnected, sock, [finish]() {
        finish(false, QJsonObject{{"error", "Backend closed the connection"}});
    });

    timer->start();
    sock->connectToServer(m_socketPath);
}

void Backend::applyStatus(const QJsonObject &obj) {
    const bool wasReachable = m_reachable;
    m_status = obj;
    m_reachable = true;
    m_lastError.clear();
    emit statusChanged();
    if (!wasReachable) emit connectionChanged();
}

void Backend::setOffline(const QString &reason) {
    const bool wasReachable = m_reachable;
    m_reachable = false;
    QString detail = reason;
    if (!m_lastError.isEmpty() && !detail.contains(m_lastError)) {
        detail = detail + " — " + m_lastError;
    }
    m_status = offlineStatus(detail);
    emit statusChanged();
    if (wasReachable) emit connectionChanged();
}

void Backend::setLastError(const QString &text) {
    if (m_lastError == text) return;
    m_lastError = text;
    emit messageChanged();
}

void Backend::ensureHubRunning() {
    const qint64 now = QDateTime::currentMSecsSinceEpoch();
    if (now - m_lastHubLaunch < 2500) return;
    m_lastHubLaunch = now;
    if (!QFile::exists(m_hubBin)) {
        setLastError("Backend hub binary not found: " + m_hubBin);
        return;
    }
    if (!QProcess::startDetached(m_hubBin, {"--daemon"})) {
        setLastError("Could not start the backend hub: " + m_hubBin);
        return;
    }
    m_lastError.clear();
    emit messageChanged();
}

void Backend::poll() {
    if (m_polling) return;
    m_polling = true;
    callHub("status", {}, [this](bool ok, const QJsonObject &obj) {
        m_polling = false;
        if (ok && obj.value("kind").toString() == "hub") {
            applyStatus(obj);
            return;
        }
        const QString reason = ok ? obj.value("error").toString("Unexpected backend reply")
                                  : "Backend is not reachable";
        setOffline(reason);
        ensureHubRunning();
    });
}

void Backend::refresh() {
    poll();
}

void Backend::startBridge() {
    callHub("start", {}, [this](bool ok, const QJsonObject &obj) {
        if (ok && obj.value("kind").toString() == "hub") {
            applyStatus(obj);
        } else {
            notify("Could not reach the backend. Starting it now…", true);
            ensureHubRunning();
            poll();
        }
    });
}

void Backend::stopBridge() {
    callHub("stop", {}, [this](bool ok, const QJsonObject &obj) {
        if (ok && obj.value("kind").toString() == "hub") {
            applyStatus(obj);
            notify("Bridge stopped. Haptics are off until you start it again.", false);
        } else {
            notify(obj.value("error").toString("Could not stop the bridge"), true);
        }
    });
}

void Backend::setOverride(const QVariantMap &values) {
    QJsonObject ov;
    for (auto it = values.constBegin(); it != values.constEnd(); ++it) {
        const QString key = it.key();
        if (key.endsWith("_enabled")) {
            ov[key] = it.value().toBool();
        } else if (key.endsWith("_percent")) {
            ov[key] = qRound(it.value().toDouble());
        }
    }
    QJsonObject extra;
    extra["override"] = ov;
    callHub("set_override", extra, [this](bool ok, const QJsonObject &obj) {
        if (ok && obj.value("kind").toString() == "hub") {
            applyStatus(obj);
        } else {
            notify(obj.value("error").toString("Could not apply the GUI settings"), true);
        }
    });
}

void Backend::clearOverride() {
    callHub("clear_override", {}, [this](bool ok, const QJsonObject &obj) {
        if (ok && obj.value("kind").toString() == "hub") {
            applyStatus(obj);
            notify("Now following the BeamNG mod settings.", false);
        } else {
            notify(obj.value("error").toString("Could not clear the GUI override"), true);
        }
    });
}

void Backend::notify(const QString &text, bool error) {
    m_toast = text;
    if (error) m_lastError = text;
    fprintf(stdout, "[gui] %s%s\n", error ? "ERROR: " : "", qPrintable(text));
    fflush(stdout);
    emit messageChanged();
    QTimer::singleShot(4500, this, [this, text]() {
        if (m_toast == text) {
            m_toast.clear();
            emit messageChanged();
        }
    });
}

void Backend::setToast(const QString &text) {
    notify(text, false);
}

void Backend::setBusy(bool busy) {
    if (m_busy == busy) return;
    m_busy = busy;
    emit busyChanged();
}

void Backend::installMod() {
    const QString zip = findModZip();
    if (zip.isEmpty()) {
        notify("Bundled BeamNG mod zip not found in: " + m_resourceDir, true);
        return;
    }
    const QString dir = modsDir();
    if (dir.isEmpty()) {
        notify("Could not find your normal user home folder. Do not run the app as root; start it as your normal user.", true);
        return;
    }
    if (!QDir().mkpath(dir)) {
        notify("Could not create the BeamNG mods folder: " + dir, true);
        return;
    }
    const QString dest = dir + "/Enhanced_PS5_DualSense_Haptics_BeamNG_Mod.zip";
    if (QFile::exists(dest) && !QFile::remove(dest)) {
        notify("Could not replace the existing mod file: " + dest, true);
        return;
    }
    if (!QFile::copy(zip, dest)) {
        notify("Could not copy the mod into " + dir, true);
        return;
    }
    auto readAll = [](const QString &path) {
        QFile f(path);
        return f.open(QIODevice::ReadOnly) ? f.readAll() : QByteArray();
    };
    const QByteArray want = readAll(zip);
    const QByteArray got = readAll(dest);
    const QByteArray wantHash = QCryptographicHash::hash(want, QCryptographicHash::Sha256);
    const QByteArray gotHash = QCryptographicHash::hash(got, QCryptographicHash::Sha256);
    if (want.isEmpty() || gotHash != wantHash || !isZipFile(dest)) {
        QFile::remove(dest);
        notify("The BeamNG mod copy could not be verified in " + dir + ". Nothing was changed.", true);
        return;
    }
    logLine(QString("BeamNG mod verified (SHA-256 %1) at %2").arg(QString::fromLatin1(wantHash.toHex()), dest));
    notify("Original BeamNG mod installed in " + dir, false);
    poll();
}

void Backend::cleanupUdev() {
    if (!m_udevTmpDir.isEmpty()) {
        QDir(m_udevTmpDir).removeRecursively();
    }
    if (m_proc) {
        m_proc->deleteLater();
        m_proc = nullptr;
    }
    setBusy(false);
}

void Backend::installUdev() {
    if (udevInstalled()) {
        notify("Controller permissions are already installed.", false);
        poll();
        return;
    }
    if (geteuid() == 0) {
        notify("Do not run the app as root. Start the AppImage as your normal user; the administrator password is asked only for this step.", true);
        return;
    }
    if (m_proc) return;
    const QString scriptSrc = m_resourceDir + "/scripts/install-udev.sh";
    const QString rulesSrc = m_resourceDir + "/scripts/70-dualsense-bridge.rules";
    if (!QFile::exists(scriptSrc) || !QFile::exists(rulesSrc)) {
        notify("The udev helper files are missing in: " + m_resourceDir + "/scripts", true);
        return;
    }
    QString pkexec = QStringLiteral("/usr/bin/pkexec");
    if (!QFile::exists(pkexec)) pkexec = QStandardPaths::findExecutable("pkexec");
    if (pkexec.isEmpty()) {
        notify("pkexec is not available. Ask an administrator to run: bash \"" + scriptSrc + "\"", true);
        return;
    }
    QString bash = QStringLiteral("/usr/bin/bash");
    if (!QFile::exists(bash)) bash = QStringLiteral("/bin/bash");

    // Copy the helper into a private temp folder. The AppImage mount is then
    // not touched by root, and the destination rule path is passed as argument.
    const QString tmp = QDir::tempPath() + QStringLiteral("/eds-udev-%1-%2").arg(getuid()).arg(QDateTime::currentMSecsSinceEpoch());
    if (!QDir().mkpath(tmp)) {
        notify("Could not create a temporary folder for the permission helper.", true);
        return;
    }
    QFile::setPermissions(tmp, QFileDevice::ReadOwner | QFileDevice::WriteOwner | QFileDevice::ExeOwner);
    const QString script = tmp + "/install-udev.sh";
    const QString rules = tmp + "/70-dualsense-bridge.rules";
    if (!QFile::copy(scriptSrc, script) || !QFile::copy(rulesSrc, rules)) {
        QDir(tmp).removeRecursively();
        notify("Could not prepare the permission helper.", true);
        return;
    }
    const auto readableByRoot = QFileDevice::ReadOwner | QFileDevice::ReadGroup | QFileDevice::ReadOther;
    QFile::setPermissions(script, readableByRoot | QFileDevice::ExeOwner | QFileDevice::ExeGroup | QFileDevice::ExeOther);
    QFile::setPermissions(rules, readableByRoot);
    m_udevTmpDir = tmp;

    setBusy(true);
    m_proc = new QProcess(this);
    m_proc->setProcessEnvironment(sanitizedPrivilegedEnv());
    m_proc->setProcessChannelMode(QProcess::SeparateChannels);
    connect(m_proc, &QProcess::errorOccurred, this, [this](QProcess::ProcessError err) {
        if (err != QProcess::FailedToStart) return;
        const QString prog = m_proc ? m_proc->program() : QStringLiteral("pkexec");
        cleanupUdev();
        notify("Could not start the administrator prompt (" + prog + "). Run this as your normal user in a terminal: pkexec bash \""
               + m_resourceDir + "/scripts/install-udev.sh\"", true);
    });
    connect(m_proc, QOverload<int, QProcess::ExitStatus>::of(&QProcess::finished), this,
            [this](int code, QProcess::ExitStatus status) {
                const QByteArray out = m_proc ? m_proc->readAllStandardOutput() : QByteArray();
                const QByteArray err = m_proc ? m_proc->readAllStandardError() : QByteArray();
                cleanupUdev();
                finishUdev(code, status == QProcess::CrashExit, out, err);
            });
    QStringList args;
    args << "--disable-internal-agent" << bash << script;
    if (!m_udevRuleDefault) args << m_udevRulePath;
    m_proc->start(pkexec, args);
}

void Backend::finishUdev(int code, bool crashed, const QByteArray &out, const QByteArray &err) {
    const QString errText = QString::fromLocal8Bit(err).trimmed();
    const QString outText = QString::fromLocal8Bit(out).trimmed();
    const QString detail = QString::fromLocal8Bit(lastLines(errText));
    const bool installed = udevInstalled();
    logLine(QString("udev helper finished: exit=%1 crashed=%2 installed=%3 stdout=\"%4\" stderr=\"%5\"")
                .arg(code).arg(crashed ? 1 : 0).arg(installed ? 1 : 0)
                .arg(outText.simplified(), errText.simplified()));

    // A real installation is detected from the rule file itself, not only from
    // the exit code.
    if (installed) {
        notify("Controller permissions installed. Reconnect the controller if it was plugged in.", false);
        poll();
        return;
    }
    if (crashed) {
        notify(QString("The permission helper stopped unexpectedly (exit %1).%2")
                   .arg(code).arg(detail.isEmpty() ? QString() : " " + detail), true);
        return;
    }
    if (code == 0) {
        notify("The permission helper finished, but the rule file was not found or does not match at " + m_udevRulePath + ".", true);
        return;
    }
    const QString lower = errText.toLower();
    if (code == 126 && (lower.contains("dismiss") || errText.isEmpty())) {
        notify("Permission request was cancelled. Nothing was changed.", true);
        return;
    }
    if (code == 127 && lower.contains("not authorized")) {
        notify("Administrator authorization failed: the request was cancelled or the password was not accepted. Nothing was changed.", true);
        return;
    }
    if (code == 126 || code == 127) {
        notify("Administrator authorization could not be completed"
               + (detail.isEmpty() ? QString(" (pkexec exit %1).").arg(code) : ": " + detail), true);
        return;
    }
    notify(QString("Permission setup failed (exit %1)%2").arg(code)
               .arg(detail.isEmpty() ? QString(".") : ": " + detail), true);
}

void Backend::openModsFolder() {
    const QString dir = modsDir();
    QDir().mkpath(dir);
    QDesktopServices::openUrl(QUrl::fromLocalFile(dir));
}

void Backend::completeFirstRun() {
    QFile marker(m_configDir + "/setup_complete");
    if (marker.open(QIODevice::WriteOnly)) {
        marker.write(QDateTime::currentDateTimeUtc().toString(Qt::ISODate).toUtf8() + "\n");
        marker.close();
    }
    if (m_firstRun) {
        m_firstRun = false;
        emit setupChanged();
    }
}

void Backend::copyDiagnostics() {
    QGuiApplication::clipboard()->setText(diagnosticsText());
    notify("Diagnostics copied to the clipboard.", false);
}

void Backend::setThemeMode(const QString &mode) {
    if (mode != "system" && mode != "dark" && mode != "light") return;
    if (m_themeMode == mode) return;
    m_themeMode = mode;
    if (m_settings) m_settings->setValue("theme", mode);
    emit themeModeChanged();
    updateDarkTheme();
}

void Backend::updateDarkTheme() {
    bool dark = false;
    if (m_themeMode == "dark") {
        dark = true;
    } else if (m_themeMode == "light") {
        dark = false;
    } else {
#if QT_VERSION >= QT_VERSION_CHECK(6, 5, 0)
        dark = QGuiApplication::styleHints()->colorScheme() == Qt::ColorScheme::Dark;
#else
        dark = QGuiApplication::palette().color(QPalette::Window).lightness() < 128;
#endif
    }
    if (dark != m_dark) {
        m_dark = dark;
        emit themeChanged();
    }
}

QString Backend::diagnosticsText() const {
    QStringList out;
    const QJsonObject st = m_status;
    out << "Enhanced DualSense Haptics Linux - diagnostics";
    out << QString("App version: %1 | Hub: %2 (%3)").arg(appVersion(), st.value("version").toString("-"), st.value("kind").toString("-"));
    out << QString("State: %1 - %2").arg(st.value("state").toString("offline"), st.value("state_detail").toString());
    const QJsonObject ctrl = st.value("controller").toObject();
    out << QString("Controller: %1 | transport=%2 | path=%3 | id=%4 | present=%5")
               .arg(ctrl.value("product").toString("-"), ctrl.value("transport").toString("-"),
                    ctrl.value("path").toString("-"), ctrl.value("product_id").toString("-"),
                    ctrl.value("present").toBool() ? "yes" : "no");
    out << QString("Control socket: %1").arg(m_socketPath);
    const QString hubBridgeSock = st.value("hub").toObject().value("bridge_socket").toString();
    out << QString("Bridge socket: %1").arg(hubBridgeSock.isEmpty() ? QFileInfo(m_socketPath).absolutePath() + "/bridge.sock" : hubBridgeSock);
    out << QString("Config dir: %1").arg(m_configDir);
    out << QString("Graphics: platform=%1, Qt Quick backend=%2")
               .arg(QGuiApplication::platformName(), qEnvironmentVariable("QT_QUICK_BACKEND", "default (hardware, auto software fallback)"));
    out << QString("udev rule: %1 (installed: %2)").arg(m_udevRulePath, udevInstalled() ? "yes" : "no");
    out << QString("BeamNG mods dir: %1 (installed: %2)").arg(modsDir().isEmpty() ? "- (run as normal user)" : modsDir(), modInstalled() ? "yes" : "no");
    out << QString("GUI override active: %1").arg(st.value("override_active").toBool() ? "yes" : "no");
    if (st.value("bridge").isObject()) {
        const QJsonObject br = st.value("bridge").toObject();
        const QJsonObject bng = br.value("beamng").toObject();
        out << "--- Bridge ---";
        out << QString("Transport: %1 | bridge version: %2 | BeamNG telemetry: %3 (last packet age %4 ms)")
                   .arg(br.value("transport").toString("-"), br.value("version").toString("-"),
                        bng.value("telemetry_connected").toBool() ? "live" : "waiting")
                   .arg(bng.value("last_packet_age_ms").toInt(-1));
        const QJsonObject tr = br.value("triggers").toObject();
        out << QString("Triggers: L2 mode=%1 start=%2 end=%3 amp=%4 | R2 mode=%5 start=%6 end=%7 amp=%8")
                   .arg(tr.value("l2_mode").toInt(), tr.value("l2_start_strength").toInt(-1), tr.value("l2_end_strength").toInt(-1), tr.value("l2_amplitude").toInt())
                   .arg(tr.value("r2_mode").toInt(), tr.value("r2_start_strength").toInt(-1), tr.value("r2_end_strength").toInt(-1), tr.value("r2_amplitude").toInt());
        const QJsonObject d = br.value("diagnostics").toObject();
        out << QString("HID writes: %1 (keep-alive %2) | audio buffer: %3 ms | uptime: %4 s")
                   .arg(d.value("hid_writes").toVariant().toLongLong())
                   .arg(d.value("hid_keepalive_writes").toVariant().toLongLong())
                   .arg(d.value("audio_buffer_ms").toDouble(), 0, 'f', 1)
                   .arg(d.value("uptime_seconds").toVariant().toLongLong());
    } else {
        out << "--- Bridge: not running ---";
    }
    const QJsonArray logs = st.value("log").toArray();
    if (!logs.isEmpty()) {
        out << "--- Hub log (last lines) ---";
        for (const QJsonValue &v : logs) out << v.toString();
    }
    const QJsonArray errs = st.value("errors").toArray();
    if (!errs.isEmpty()) {
        out << "--- Errors ---";
        for (const QJsonValue &v : errs) out << v.toString();
    }
    return out.join('\n');
}

// ---------------------------------------------------------------------------
// Self-test (EDS_GUI_SELFTEST=1). Exercises GUI -> hub -> backend commands and
// optional screenshots without requiring a physical controller.
// ---------------------------------------------------------------------------

void Backend::selftestLog(const QString &text) {
    fprintf(stdout, "SELFTEST %s\n", qPrintable(text));
    fflush(stdout);
}

// Drives Backend::installUdev() against a fake pkexec chosen through PATH.
// The fake reads <dir>/scenario and writes <dir>/calls + <dir>/env, where dir is
// the folder of EDS_UDEV_RULE_PATH (a test-only override of the rule path).
void Backend::selftestUdevStep(int step) {
    const QString dir = QFileInfo(m_udevRulePath).absolutePath();
    QDir().mkpath(dir);
    auto setScenario = [&dir](const QString &name) {
        QFile f(dir + "/scenario");
        if (f.open(QIODevice::WriteOnly | QIODevice::Truncate)) f.write(name.toUtf8() + "\n");
    };
    auto clearCalls = [&dir]() { QFile::remove(dir + "/calls"); QFile::remove(dir + "/env"); };

    switch (step) {
    case 0: {
        QFile::remove(m_udevRulePath);
        clearCalls();
        setScenario("success");
        selftestCheck(!udevInstalled(), "udev rule is absent before install (test path " + m_udevRulePath + ")");
        installUdev();
        QTimer::singleShot(900, this, [this, dir]() {
            selftestCheck(udevInstalled(), "udev helper success: rule detected as installed");
            selftestCheck(m_toast.contains("installed", Qt::CaseInsensitive) && !m_toast.contains("cancelled"),
                          "success toast: " + m_toast);
            QFile envFile(dir + "/env");
            const QByteArray envDump = envFile.open(QIODevice::ReadOnly) ? envFile.readAll() : QByteArray();
            bool clean = !envDump.isEmpty();
            for (const char *bad : {"LD_LIBRARY_PATH=", "QT_PLUGIN_PATH=", "QML_IMPORT_PATH=", "QML2_IMPORT_PATH=",
                                    "QT_QPA_PLATFORM_PLUGIN_PATH=", "EDS_APPDIR=", "EDS_RESOURCE_DIR=",
                                    "APPIMAGE=", "APPDIR=", "EDS_CONFIG_DIR=", "PYTHONPATH=", "LD_PRELOAD="}) {
                if (envDump.contains(bad)) {
                    clean = false;
                    selftestLog(QString("variables leaked to pkexec: %1").arg(bad));
                }
            }
            selftestCheck(clean, "pkexec received a clean environment (no AppImage or Qt library paths)");
            selftestCheck(envDump.contains("DBUS_SESSION_BUS_ADDRESS=") || envDump.contains("WAYLAND_DISPLAY="),
                          "pkexec kept the session variables for the polkit prompt");
            QFile callsFile(dir + "/calls");
            const int calls = callsFile.open(QIODevice::ReadOnly) ? callsFile.readAll().count('\n') : 0;
            selftestCheck(calls == 1, "pkexec was called once for the first install");
            selftestUdevStep(1);
        });
        break;
    }
    case 1:
        setScenario("fail"); // if pkexec were called again, the rule would not be written
        installUdev();
        QTimer::singleShot(600, this, [this, dir]() {
            QFile callsFile(dir + "/calls");
            const int calls = callsFile.open(QIODevice::ReadOnly) ? callsFile.readAll().count('\n') : 0;
            selftestCheck(calls == 1, "already installed: pkexec is not called again");
            selftestCheck(udevInstalled() && m_toast.contains("already installed"), "already installed toast: " + m_toast);
            selftestUdevStep(2);
        });
        break;
    case 2:
        QFile::remove(m_udevRulePath);
        clearCalls();
        setScenario("cancel");
        installUdev();
        QTimer::singleShot(800, this, [this]() {
            selftestCheck(!udevInstalled(), "cancelled request: rule is not installed");
            selftestCheck(m_toast.contains("Permission request was cancelled"), "cancel toast: " + m_toast);
            selftestCheck(!m_lastError.contains("authorization failed"), "cancel is not reported as authorization failure");
            selftestUdevStep(3);
        });
        break;
    case 3:
        clearCalls();
        setScenario("denied");
        installUdev();
        QTimer::singleShot(800, this, [this]() {
            selftestCheck(!udevInstalled(), "denied request: rule is not installed");
            selftestCheck(m_toast.contains("Administrator authorization failed") && m_toast.contains("was not accepted"),
                          "denied toast: " + m_toast);
            selftestCheck(!m_toast.contains("Permission request was cancelled"), "denied is not reported as a plain cancel");
            selftestUdevStep(4);
        });
        break;
    case 4:
        clearCalls();
        setScenario("agent");
        installUdev();
        QTimer::singleShot(800, this, [this]() {
            selftestCheck(m_toast.contains("No authentication agent found"), "missing polkit agent: " + m_toast);
            selftestCheck(!m_toast.contains("Permission request was cancelled"), "missing agent is not reported as cancel");
            selftestUdevStep(5);
        });
        break;
    case 5:
        clearCalls();
        setScenario("fail");
        installUdev();
        QTimer::singleShot(800, this, [this]() {
            selftestCheck(m_toast.contains("Permission setup failed (exit 3)") && m_toast.contains("Permission denied"),
                          "helper failure reported with exit code and stderr: " + m_toast);
            selftestCheck(!m_toast.contains("cancelled"), "helper failure is not reported as cancel");
            selftestUdevStep(6);
        });
        break;
    case 6:
        clearCalls();
        setScenario("nocreate");
        installUdev();
        QTimer::singleShot(800, this, [this]() {
            selftestCheck(!udevInstalled(), "helper exit 0 without a rule is not accepted as success");
            selftestCheck(m_toast.contains("not found or does not match"), "exit 0 without rule: " + m_toast);
            selftestUdevStep(7);
        });
        break;
    case 7:
        clearCalls();
        setScenario("success");
        installUdev();
        QTimer::singleShot(900, this, [this, dir]() {
            selftestCheck(udevInstalled() && m_toast.contains("installed"), "final install succeeds again: " + m_toast);
            QFile::remove(m_udevRulePath);
            QFile::remove(dir + "/scenario");
            selftestCheck(!QFile::exists(m_udevTmpDir), "temporary udev helper folder was removed");
            selftestFinish();
        });
        break;
    default:
        selftestFinish();
        break;
    }
}

void Backend::selftestCheck(bool ok, const QString &name) {
    m_selftestChecks++;
    if (!ok) m_selftestFails++;
    fprintf(stdout, "SELFTEST %s: %s\n", ok ? "ok" : "FAIL", qPrintable(name));
    fflush(stdout);
}

void Backend::selftestFinish() {
    if (m_selftestDone) return;
    m_selftestDone = true;
    fprintf(stdout, "SELFTEST %s: %d checks, %d failed\n",
            m_selftestFails == 0 ? "PASS" : "FAIL", m_selftestChecks, m_selftestFails);
    fflush(stdout);
    QTimer::singleShot(80, qApp, [this]() { QCoreApplication::exit(m_selftestFails == 0 ? 0 : 1); });
}

void Backend::runSelfTest() {
    m_selftestDone = false;
    m_selftestChecks = 0;
    m_selftestFails = 0;
    auto *deadline = new QTimer(this);
    deadline->setSingleShot(true);
    connect(deadline, &QTimer::timeout, this, [this]() {
        if (m_selftestDone) return;
        selftestCheck(false, "self-test finished within timeout");
        selftestFinish();
    });
    deadline->start(30000);
    if (qEnvironmentVariable("EDS_GUI_SELFTEST_UDEV") == "1") {
        QTimer::singleShot(300, this, [this]() { selftestUdevStep(0); });
        return;
    }
    QTimer::singleShot(300, this, [this]() { selftestWaitHub(40); });
}

void Backend::selftestWaitHub(int tries) {
    if (m_reachable) {
        selftestCheck(true, "hub reachable on " + m_socketPath);
        selftestInstallMod();
        return;
    }
    if (tries <= 0) {
        selftestCheck(false, "hub reachable on " + m_socketPath + " (" + m_lastError + ")");
        selftestFinish();
        return;
    }
    poll();
    QTimer::singleShot(250, this, [this, tries]() { selftestWaitHub(tries - 1); });
}

void Backend::selftestInstallMod() {
    installMod();
    QTimer::singleShot(500, this, [this]() {
        const QString dest = modsDir() + "/Enhanced_PS5_DualSense_Haptics_BeamNG_Mod.zip";
        selftestCheck(QFile::exists(dest), "original BeamNG mod installed to " + dest);
        QFile src(findModZip());
        QFile dst(dest);
        const bool sameBytes = src.open(QIODevice::ReadOnly) && dst.open(QIODevice::ReadOnly) && src.readAll() == dst.readAll();
        selftestCheck(sameBytes && isZipFile(dest), "installed BeamNG mod is a valid ZIP identical to the bundled mod");
        callHub("status", {}, [this](bool ok, const QJsonObject &obj) {
            selftestCheck(ok && obj.value("resources").toObject().value("beamng_mod_installed").toBool(),
                          "hub reports the BeamNG mod as installed");
            selftestCheck(ok && obj.value("resources").toObject().value("beamng_mods_dir").toString() == modsDir(),
                          "hub reports the same BeamNG mods folder as the GUI: " + modsDir());
            selftestOverride();
        });
    });
}

void Backend::selftestOverride() {
    QVariantMap values;
    values["haptics_master_enabled"] = true;
    values["haptics_master_percent"] = 55;
    values["l2_brake_enabled"] = true;
    values["l2_brake_percent"] = 120;
    setOverride(values);
    QTimer::singleShot(700, this, [this]() {
        callHub("status", {}, [this](bool ok, const QJsonObject &obj) {
            selftestCheck(ok && obj.value("override_active").toBool(), "hub reports GUI override active");
            const QJsonObject ov = obj.value("override").toObject();
            selftestCheck(ov.value("haptics_master_percent").toInt() == 55 && ov.value("l2_brake_percent").toInt() == 120,
                          "hub stored override values (master 55, L2 brake 120)");
            selftestCheck(QFile::exists(m_configDir + "/gui_override.json"), "override file written: " + m_configDir + "/gui_override.json");
            if (obj.value("bridge").isObject()) {
                const QJsonObject br = obj.value("bridge").toObject();
                const QJsonObject set = br.value("settings").toObject();
                selftestCheck(br.value("override_active").toBool(), "bridge reports GUI override active");
                selftestCheck(set.value("haptics").toObject().value("master_percent").toInt() == 55,
                              "bridge effective master percent = 55");
                selftestCheck(set.value("adaptive_triggers").toObject().value("l2_brake_percent").toInt() == 120,
                              "bridge effective L2 brake percent = 120");
                selftestCheck(br.value("diagnostics").toObject().value("override_path").toString() == m_configDir + "/gui_override.json",
                              "bridge resolves the shared override path");
            } else {
                selftestLog("no bridge child is running (no controller attached); hub-level override checks only");
            }
            selftestClearOverride();
        });
    });
}

void Backend::selftestClearOverride() {
    clearOverride();
    QTimer::singleShot(600, this, [this]() {
        callHub("status", {}, [this](bool ok, const QJsonObject &obj) {
            selftestCheck(ok && !obj.value("override_active").toBool(), "override cleared through hub");
            selftestCheck(!QFile::exists(m_configDir + "/gui_override.json"), "override file removed");
            if (obj.value("bridge").isObject()) {
                const QJsonObject br = obj.value("bridge").toObject();
                selftestCheck(!br.value("override_active").toBool(), "bridge follows BeamNG settings again");
            }
            selftestStopBridge();
        });
    });
}

void Backend::selftestStopBridge() {
    stopBridge();
    QTimer::singleShot(800, this, [this]() {
        callHub("status", {}, [this](bool ok, const QJsonObject &obj) {
            const QString st = obj.value("state").toString();
            selftestCheck(ok && st == "stopped", "stop command stops the bridge (state=" + st + ")");
            selftestStartBridge();
        });
    });
}

void Backend::selftestStartBridge() {
    startBridge();
    QTimer::singleShot(1000, this, [this]() {
        callHub("status", {}, [this](bool ok, const QJsonObject &obj) {
            const QString st = obj.value("state").toString();
            selftestCheck(ok && st != "stopped" && st != "error" && st != "offline",
                          "start command resumes the bridge (state=" + st + ")");
            selftestScreenshot();
        });
    });
}

void Backend::selftestScreenshot() {
    const QString setupPath = qEnvironmentVariable("EDS_GUI_SCREENSHOT_SETUP");
    const QString mainPath = qEnvironmentVariable("EDS_GUI_SCREENSHOT");
    auto grabTo = [this](const QString &path, const QString &name) {
        QImage image;
        const auto windows = QGuiApplication::topLevelWindows();
        for (QWindow *w : windows) {
            if (auto *qw = qobject_cast<QQuickWindow *>(w)) {
                image = qw->grabWindow();
                if (!image.isNull()) break;
            }
        }
        const bool saved = !image.isNull() && image.save(path);
        const qint64 size = QFileInfo(path).size();
        selftestCheck(saved && size > 2000, name + " saved: " + path + " (" + QString::number(size) + " bytes)");
    };
    auto finish = [this]() { selftestFinish(); };
    if (setupPath.isEmpty() && mainPath.isEmpty()) {
        completeFirstRun();
        finish();
        return;
    }
    if (!setupPath.isEmpty()) {
        QTimer::singleShot(500, this, [=]() {
            grabTo(setupPath, "setup screenshot");
            if (!mainPath.isEmpty()) {
                completeFirstRun();
                QTimer::singleShot(600, this, [=]() {
                    grabTo(mainPath, "main screenshot");
                    finish();
                });
            } else {
                completeFirstRun();
                finish();
            }
        });
        return;
    }
    completeFirstRun();
    QTimer::singleShot(600, this, [=]() {
        grabTo(mainPath, "main screenshot");
        finish();
    });
}
