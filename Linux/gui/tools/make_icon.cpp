// Small build-time icon generator for Enhanced DualSense Haptics.
// Usage: make_icon <output.png> [size]
#include <QGuiApplication>
#include <QImage>
#include <QLinearGradient>
#include <QPainter>
#include <QPainterPath>
#include <QRadialGradient>

static void drawIcon(QPainter &p, int S) {
    p.setRenderHint(QPainter::Antialiasing, true);
    const qreal s = S / 512.0;

    // Background: rounded square with navy gradient.
    QLinearGradient bg(0, 0, 0, S);
    bg.setColorAt(0.0, QColor("#14263d"));
    bg.setColorAt(0.55, QColor("#0e1a2c"));
    bg.setColorAt(1.0, QColor("#091220"));
    QPainterPath outer;
    outer.addRoundedRect(QRectF(16 * s, 16 * s, 480 * s, 480 * s), 96 * s, 96 * s);
    p.fillPath(outer, bg);

    // Soft top glow.
    QRadialGradient glow(QPointF(S / 2.0, 150 * s), 300 * s);
    glow.setColorAt(0.0, QColor(83, 168, 255, 70));
    glow.setColorAt(1.0, QColor(83, 168, 255, 0));
    p.fillPath(outer, glow);

    p.save();
    p.setClipPath(outer);

    // Haptic wave arcs left and right.
    p.setBrush(Qt::NoBrush);
    for (int i = 0; i < 3; ++i) {
        QPen pen(QColor(83, 190, 255, 190 - i * 45));
        pen.setWidthF((7 - i * 1.4) * s);
        pen.setCapStyle(Qt::RoundCap);
        p.setPen(pen);
        qreal r = (252 + i * 26) * s;
        QRectF rect(S / 2.0 - r, 268 * s - r, 2 * r, 2 * r);
        p.drawArc(rect, (150 - i * 6) * 16, (60 + i * 4) * 16);
        p.drawArc(rect, (-30 - i * 6) * 16, (60 + i * 4) * 16);
    }

    // Controller body.
    p.setPen(Qt::NoPen);
    QLinearGradient bodyGrad(0, 170 * s, 0, 410 * s);
    bodyGrad.setColorAt(0.0, QColor("#ffffff"));
    bodyGrad.setColorAt(1.0, QColor("#c9d6e8"));

    // Grips.
    p.save();
    p.translate(148 * s, 330 * s);
    p.rotate(-14);
    p.setBrush(bodyGrad);
    p.drawRoundedRect(QRectF(-58 * s, -52 * s, 116 * s, 176 * s), 56 * s, 56 * s);
    p.restore();
    p.save();
    p.translate(364 * s, 330 * s);
    p.rotate(14);
    p.setBrush(bodyGrad);
    p.drawRoundedRect(QRectF(-58 * s, -52 * s, 116 * s, 176 * s), 56 * s, 56 * s);
    p.restore();

    // Main body.
    p.setBrush(bodyGrad);
    p.drawRoundedRect(QRectF(108 * s, 186 * s, 296 * s, 150 * s), 66 * s, 66 * s);
    QRadialGradient bodyLight(QPointF(256 * s, 205 * s), 190 * s);
    bodyLight.setColorAt(0.0, QColor(255, 255, 255, 150));
    bodyLight.setColorAt(1.0, QColor(255, 255, 255, 0));
    p.setBrush(bodyLight);
    p.drawRoundedRect(QRectF(108 * s, 186 * s, 296 * s, 150 * s), 66 * s, 66 * s);

    // Touchpad.
    p.setBrush(QColor(16, 28, 46, 235));
    p.drawRoundedRect(QRectF(214 * s, 200 * s, 84 * s, 54 * s), 12 * s, 12 * s);
    p.setBrush(Qt::NoBrush);
    QPen padPen(QColor(83, 168, 255, 120));
    padPen.setWidthF(2 * s);
    p.setPen(padPen);
    p.drawRoundedRect(QRectF(214 * s, 200 * s, 84 * s, 54 * s), 12 * s, 12 * s);

    // Light bar.
    QLinearGradient barGrad(196 * s, 0, 316 * s, 0);
    barGrad.setColorAt(0.0, QColor("#2f8fff"));
    barGrad.setColorAt(0.5, QColor("#7fe3ff"));
    barGrad.setColorAt(1.0, QColor("#2f8fff"));
    p.setPen(Qt::NoPen);
    p.setBrush(QColor(83, 190, 255, 70));
    p.drawRoundedRect(QRectF(186 * s, 172 * s, 140 * s, 24 * s), 12 * s, 12 * s);
    p.setBrush(barGrad);
    p.drawRoundedRect(QRectF(196 * s, 180 * s, 120 * s, 10 * s), 5 * s, 5 * s);

    // Thumbsticks.
    auto stick = [&](qreal cx, qreal cy) {
        p.setBrush(QColor("#0f1c30"));
        p.drawEllipse(QPointF(cx * s, cy * s), 27 * s, 27 * s);
        p.setBrush(QColor("#243a59"));
        p.drawEllipse(QPointF(cx * s, cy * s), 17 * s, 17 * s);
        p.setBrush(QColor("#3c5a80"));
        p.drawEllipse(QPointF(cx * s, (cy - 3) * s), 9 * s, 9 * s);
    };
    stick(186, 304);
    stick(326, 304);

    // D-pad.
    p.setBrush(QColor("#b9c8dc"));
    p.drawRoundedRect(QRectF(122 * s, 262 * s, 46 * s, 15 * s), 5 * s, 5 * s);
    p.drawRoundedRect(QRectF(137.5 * s, 246.5 * s, 15 * s, 46 * s), 5 * s, 5 * s);

    // Face buttons.
    const QColor face[4] = {QColor("#7fb8ff"), QColor("#8fe0a8"), QColor("#ffb27f"), QColor("#ff8f9c")};
    const QPointF pos[4] = {QPointF(390 * s, 250 * s), QPointF(406 * s, 268 * s), QPointF(374 * s, 268 * s), QPointF(390 * s, 286 * s)};
    for (int i = 0; i < 4; ++i) {
        p.setBrush(QColor(15, 28, 48, 230));
        p.drawEllipse(pos[i], 10 * s, 10 * s);
        p.setBrush(face[i]);
        p.drawEllipse(pos[i], 5.5 * s, 5.5 * s);
    }

    // Small haptic pulse mark on the touchpad.
    p.setBrush(Qt::NoBrush);
    QPen markPen(QColor(127, 227, 255, 230));
    markPen.setWidthF(3 * s);
    markPen.setCapStyle(Qt::RoundCap);
    p.setPen(markPen);
    p.drawLine(QPointF(240 * s, 233 * s), QPointF(254 * s, 219 * s));
    p.drawLine(QPointF(254 * s, 219 * s), QPointF(254 * s, 242 * s));
    p.drawLine(QPointF(254 * s, 242 * s), QPointF(272 * s, 233 * s));

    p.restore();

    // Outer border.
    p.setBrush(Qt::NoBrush);
    QPen border(QColor(255, 255, 255, 26));
    border.setWidthF(3 * s);
    p.setPen(border);
    p.drawRoundedRect(QRectF(18 * s, 18 * s, 476 * s, 476 * s), 94 * s, 94 * s);
}

int main(int argc, char **argv) {
    QGuiApplication app(argc, argv);
    const QString out = argc > 1 ? QString::fromLocal8Bit(argv[1]) : QStringLiteral("enhanced-dualsense.png");
    const int size = argc > 2 ? QString::fromLocal8Bit(argv[2]).toInt() : 512;
    if (size <= 0 || size > 4096) {
        fprintf(stderr, "invalid size\n");
        return 1;
    }
    QImage image(size, size, QImage::Format_ARGB32_Premultiplied);
    image.fill(Qt::transparent);
    QPainter p(&image);
    drawIcon(p, size);
    p.end();
    if (!image.save(out)) {
        fprintf(stderr, "could not save %s\n", qPrintable(out));
        return 1;
    }
    printf("wrote %s (%dx%d)\n", qPrintable(out), size, size);
    return 0;
}
