#include "widgets.h"
#include "i18n.h"

#include <QContextMenuEvent>
#include <QFontMetrics>
#include <QMouseEvent>
#include <QPainter>
#include <QPaintEvent>

// ---------------------------------------------------------------------------
// VideoWidget : affiche la derniere image BGRA recue (deja convertie en QImage).

VideoWidget::VideoWidget(QWidget* parent, const Theme& theme) : QWidget(parent), theme_(theme) {
    setObjectName(QStringLiteral("relaiVideoWidget"));
    setMinimumHeight(160);
    setSizePolicy(QSizePolicy::Expanding, QSizePolicy::Expanding);
    setAttribute(Qt::WA_OpaquePaintEvent, true);
}

void VideoWidget::setFrame(const QImage& image) {
    frame_ = image;
    hasFrame_ = !image.isNull();
    update();
}

void VideoWidget::clearFrame() {
    if (!hasFrame_ && frame_.isNull())
        return;
    frame_ = QImage();
    hasFrame_ = false;
    update();
}

void VideoWidget::setPlaceholder(const QString& title, const QString& subtitle) {
    if (title_ == title && subtitle_ == subtitle)
        return;
    title_ = title;
    subtitle_ = subtitle;
    update();
}

void VideoWidget::contextMenuEvent(QContextMenuEvent* event) {
    if (contextMenuHandler_) {
        contextMenuHandler_(event->globalPos());
        event->accept();
        return;
    }
    QWidget::contextMenuEvent(event);
}

void VideoWidget::mouseDoubleClickEvent(QMouseEvent* event) {
    if (doubleClickHandler_ && event->button() == Qt::LeftButton) {
        doubleClickHandler_();
        event->accept();
        return;
    }
    QWidget::mouseDoubleClickEvent(event);
}

void VideoWidget::paintEvent(QPaintEvent*) {
    QPainter p(this);
    p.fillRect(rect(), theme_.content);
    const QRect area = rect().adjusted(1, 1, -1, -1);
    if (hasFrame_) {
        QSize sz = frame_.size();
        sz.scale(area.size(), Qt::KeepAspectRatio);
        const QRect target(area.x() + (area.width() - sz.width()) / 2, area.y() + (area.height() - sz.height()) / 2,
                           sz.width(), sz.height());
        p.setRenderHint(QPainter::SmoothPixmapTransform, true);
        p.drawImage(target, frame_);
    } else {
        QFont titleFont = font();
        titleFont.setBold(true);
        titleFont.setPointSizeF(titleFont.pointSizeF() + 1.0);
        QFont subFont = font();
        subFont.setPointSizeF(subFont.pointSizeF() - 1.0);
        const QFontMetrics titleFm(titleFont);
        const QFontMetrics subFm(subFont);
        const int gap = subtitle_.isEmpty() ? 0 : 6;
        const int subH = subtitle_.isEmpty() ? 0 : subFm.height();
        const int total = titleFm.height() + gap + subH;
        int y = area.center().y() - total / 2;
        const QString title = title_.isEmpty() ? trText("Aucun flux") : title_;
        p.setFont(titleFont);
        p.setPen(theme_.text);
        const QRect titleRect(area.left() + 16, y, area.width() - 32, titleFm.height());
        p.drawText(titleRect, Qt::AlignHCenter | Qt::AlignVCenter, title);
        y += titleFm.height() + gap;
        if (!subtitle_.isEmpty()) {
            p.setFont(subFont);
            p.setPen(theme_.muted);
            const QRect subRect(area.left() + 16, y, area.width() - 32, subH);
            p.drawText(subRect, Qt::AlignHCenter | Qt::AlignVCenter, subtitle_);
        }
    }
    p.setRenderHint(QPainter::Antialiasing, true);
    p.setPen(QPen(theme_.border, 1));
    p.setBrush(Qt::NoBrush);
    p.drawRoundedRect(rect().adjusted(0, 0, -1, -1), 6, 6);
}
