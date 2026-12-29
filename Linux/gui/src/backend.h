#pragma once

#include <QJsonObject>
#include <QObject>
#include <QProcess>
#include <QSettings>
#include <QTimer>
#include <QVariantMap>
#include <functional>

class Backend : public QObject {
    Q_OBJECT
    Q_PROPERTY(QVariantMap status READ status NOTIFY statusChanged)
    Q_PROPERTY(bool hubReachable READ hubReachable NOTIFY connectionChanged)
    Q_PROPERTY(QString lastError READ lastError NOTIFY messageChanged)
    Q_PROPERTY(QString toast READ toast NOTIFY messageChanged)
    Q_PROPERTY(QString appVersion READ appVersion CONSTANT)
    Q_PROPERTY(QString themeMode READ themeMode WRITE setThemeMode NOTIFY themeModeChanged)
    Q_PROPERTY(bool darkTheme READ darkTheme NOTIFY themeChanged)
    Q_PROPERTY(bool firstRun READ firstRun NOTIFY setupChanged)
    Q_PROPERTY(bool busy READ busy NOTIFY busyChanged)
    Q_PROPERTY(QString diagnosticsText READ diagnosticsText NOTIFY statusChanged)
    Q_PROPERTY(QString monoFont READ monoFont CONSTANT)

public:
    explicit Backend(QObject *parent = nullptr);

    QVariantMap status() const;
    bool hubReachable() const { return m_reachable; }
    QString lastError() const { return m_lastError; }
    QString toast() const { return m_toast; }
    QString appVersion() const { return QStringLiteral("1.0.2"); }
    QString themeMode() const { return m_themeMode; }
    bool darkTheme() const { return m_dark; }
    bool firstRun() const { return m_firstRun; }
    bool busy() const { return m_busy; }
    QString diagnosticsText() const;
    QString monoFont() const { return m_monoFont; }

    Q_INVOKABLE void refresh();
    Q_INVOKABLE void startBridge();
    Q_INVOKABLE void stopBridge();
    Q_INVOKABLE void setOverride(const QVariantMap &values);
    Q_INVOKABLE void clearOverride();
    Q_INVOKABLE void installMod();
    Q_INVOKABLE void installUdev();
    Q_INVOKABLE void openModsFolder();
    Q_INVOKABLE void completeFirstRun();
    Q_INVOKABLE void copyDiagnostics();
    Q_INVOKABLE void setThemeMode(const QString &mode);
    Q_INVOKABLE void setToast(const QString &text);
    Q_INVOKABLE QString modsDir() const;
    Q_INVOKABLE QString findModZip() const;
    Q_INVOKABLE bool udevInstalled() const;
    Q_INVOKABLE bool modInstalled() const;
    Q_INVOKABLE void runSelfTest();

protected:
    bool eventFilter(QObject *watched, QEvent *event) override;

signals:
    void statusChanged();
    void connectionChanged();
    void messageChanged();
    void themeModeChanged();
    void themeChanged();
    void setupChanged();
    void busyChanged();

private:
    void callHub(const QString &cmd, const QJsonObject &extra,
                 std::function<void(bool, const QJsonObject &)> cb);
    void poll();
    void applyStatus(const QJsonObject &obj);
    void setOffline(const QString &reason);
    void ensureHubRunning();
    void updateDarkTheme();
    void notify(const QString &text, bool error);
    void setBusy(bool busy);
    void setLastError(const QString &text);
    void finishUdev(int code, bool crashed, const QByteArray &out, const QByteArray &err);
    void cleanupUdev();
    QJsonObject offlineStatus(const QString &reason) const;

    // Self-test helpers (EDS_GUI_SELFTEST=1)
    void selftestWaitHub(int tries);
    void selftestInstallMod();
    void selftestOverride();
    void selftestClearOverride();
    void selftestStopBridge();
    void selftestStartBridge();
    void selftestScreenshot();
    void selftestUdevStep(int step);
    void selftestCheck(bool ok, const QString &name);
    void selftestLog(const QString &text);
    void selftestFinish();

    QString m_resourceDir;
    QString m_configDir;
    QString m_hubBin;
    QString m_socketPath;
    QString m_udevRulePath;
    QString m_monoFont;
    QString m_udevTmpDir;
    int m_udevRuleDefault = 1;

    QJsonObject m_status;
    bool m_reachable = false;
    bool m_polling = false;
    bool m_busy = false;
    bool m_dark = false;
    bool m_firstRun = true;
    QString m_lastError;
    QString m_toast;
    QString m_themeMode;

    QTimer *m_pollTimer = nullptr;
    QSettings *m_settings = nullptr;
    QProcess *m_proc = nullptr;
    int m_udevStage = 0;
    qint64 m_lastHubLaunch = 0;
    int m_reqId = 0;

    bool m_selftestDone = false;
    int m_selftestChecks = 0;
    int m_selftestFails = 0;
};
