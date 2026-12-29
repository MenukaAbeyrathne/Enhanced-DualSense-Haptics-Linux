#include "backend.h"

#include <QFontDatabase>
#include <QGuiApplication>
#include <QIcon>
#include <QQmlApplicationEngine>
#include <QQmlContext>
#include <QQuickStyle>
#include <QQuickWindow>
#include <QTimer>

#include <unistd.h>

namespace {
// Choose a real font that ships with Linux / KDE desktops. No hard-coded
// macOS or Windows family names, and no comma separated description strings.
QFont pickAppFont() {
    const QFontDatabase db;
    const QStringList families = db.families();
    static const char *const preferred[] = {
        "Noto Sans", "Cantarell", "Liberation Sans", "DejaVu Sans", "FreeSans",
    };
    for (const char *name : preferred) {
        const QString candidate = QString::fromLatin1(name);
        if (families.contains(candidate, Qt::CaseInsensitive)) {
            QFont font(candidate);
            return font;
        }
    }
    return QFontDatabase::systemFont(QFontDatabase::GeneralFont);
}
} // namespace

int main(int argc, char *argv[]) {
    // The GUI (and the hub it starts) must never run as root. AppRun re-launches
    // it as the invoking user when it was started through sudo/doas.
    if (geteuid() == 0) {
        fprintf(stderr,
                "enhanced-dualsense-gui: refusing to run as root.\n"
                "Run the AppImage as your normal user. Administrator rights are "
                "requested only for the udev rule.\n");
        return 1;
    }

    QGuiApplication app(argc, argv);
    QCoreApplication::setOrganizationName("EnhancedDualSense");
    QCoreApplication::setApplicationName("enhanced-dualsense-gui");
    QCoreApplication::setApplicationVersion("1.0.2");
    QGuiApplication::setDesktopFileName("enhanced-dualsense");
    QGuiApplication::setFont(pickAppFont());

    // The interface paints its own controls; the Basic style keeps resource
    // use low and gives identical behaviour in dark and light themes.
    QQuickStyle::setStyle("Basic");

    Backend backend;
    QQmlApplicationEngine engine;
    engine.rootContext()->setContextProperty("backend", &backend);
    engine.load(QUrl(QStringLiteral("qrc:/qml/Main.qml")));
    if (engine.rootObjects().isEmpty()) {
        fprintf(stderr, "enhanced-dualsense-gui: failed to load QML\n");
        return 1;
    }

    if (auto *window = qobject_cast<QQuickWindow *>(engine.rootObjects().constFirst())) {
        window->setIcon(QIcon(QStringLiteral("qrc:/icons/enhanced-dualsense.png")));
    }

    const bool selftest = qEnvironmentVariable("EDS_GUI_SELFTEST") == "1";
    if (selftest) {
        QTimer::singleShot(200, &backend, &Backend::runSelfTest);
    }
    return app.exec();
}
