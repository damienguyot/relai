#include "theme.h"

#include <QApplication>
#include <QPainter>
#include <QPalette>
#include <QPixmap>
#include <QWidget>

QColor mixColor(const QColor& from, const QColor& to, qreal t) {
    const qreal u = 1.0 - t;
    return QColor::fromRgbF(from.redF() * u + to.redF() * t, from.greenF() * u + to.greenF() * t,
                            from.blueF() * u + to.blueF() * t);
}

Theme resolveTheme(QWidget* infoFrame, QWidget* container) {
    const QPalette infoPal = infoFrame->palette();
    const QPalette containerPal = container->palette();
    Theme t;
    t.content = infoPal.color(QPalette::Window);
    t.chrome = containerPal.color(QPalette::Window);
    if (t.chrome == t.content)
        t.chrome = t.content.lighter(112);
    t.text = infoPal.color(QPalette::WindowText);
    t.selectedText = infoPal.color(QPalette::HighlightedText);
    if (t.selectedText.lightness() == t.content.lightness())
        t.selectedText = t.text.lighter(130);
    t.accent = qApp ? qApp->palette().color(QPalette::Highlight) : t.text;
    t.border = mixColor(t.content, t.text, 0.16);
    t.muted = mixColor(t.content, t.text, 0.62);
    t.card = t.chrome;
    return t;
}

QIcon makeTabIcon(const QString& kind, const Theme& theme) {
    auto paint = [&](const QColor& color, const QColor& dot) {
        QPixmap pm(16, 16);
        pm.fill(Qt::transparent);
        QPainter p(&pm);
        p.setRenderHint(QPainter::Antialiasing, true);
        p.setPen(QPen(color, 1.4));
        if (kind == "stream") {
            p.drawRoundedRect(QRectF(2, 4, 12, 9), 2, 2);
            p.drawLine(QPointF(6, 13), QPointF(10, 13));
            p.setBrush(dot);
            p.setPen(Qt::NoPen);
            p.drawEllipse(QPointF(8, 8.5), 2.0, 2.0);
        } else if (kind == "info") {
            p.drawEllipse(QRectF(2, 2, 12, 12));
            p.drawLine(QPointF(8, 5), QPointF(8, 8));
            p.setBrush(color);
            p.drawEllipse(QPointF(8, 11), 0.9, 0.9);
        } else {
            p.drawRoundedRect(QRectF(2, 3, 12, 10), 2, 2);
            p.drawLine(QPointF(5, 6), QPointF(11, 6));
            p.drawLine(QPointF(5, 9), QPointF(9, 9));
        }
        p.end();
        return pm;
    };
    QIcon icon;
    icon.addPixmap(paint(theme.text, theme.accent), QIcon::Normal, QIcon::Off);
    const QPixmap active = paint(theme.selectedText, theme.accent);
    icon.addPixmap(active, QIcon::Normal, QIcon::On);
    icon.addPixmap(active, QIcon::Selected, QIcon::Off);
    icon.addPixmap(active, QIcon::Selected, QIcon::On);
    return icon;
}
