#include "widgets.h"
#include "i18n.h"

#include <QContextMenuEvent>
#include <QFontMetrics>
#include <QFrame>
#include <QMouseEvent>
#include <QPainter>
#include <QPaintEvent>

CollapsiblePane::CollapsiblePane(QWidget* parent) : QWidget(parent) {
    setSizePolicy(QSizePolicy::Expanding, QSizePolicy::Expanding);
}

QSize CollapsiblePane::minimumSizeHint() const {
    return QSize(0, 0);
}

ScrollPage::ScrollPage(QWidget* parent) : QScrollArea(parent) {
    setFrameShape(QFrame::NoFrame);
    setWidgetResizable(true);
    setSizePolicy(QSizePolicy::Expanding, QSizePolicy::Expanding);
    viewport()->setAutoFillBackground(false);
}

QSize ScrollPage::minimumSizeHint() const {
    return QSize(0, 0);
}

ActivePageStack::ActivePageStack(QWidget* parent) : QStackedWidget(parent) {
    connect(this, QOverload<int>::of(&QStackedWidget::currentChanged), this, [this](int) { updateGeometry(); });
}

QSize ActivePageStack::sizeHint() const {
    const QWidget* page = currentWidget();
    return page ? page->sizeHint().expandedTo(page->minimumSize()) : QSize(0, 0);
}

QSize ActivePageStack::minimumSizeHint() const {
    const QWidget* page = currentWidget();
    if (!page)
        return QSize(0, 0);
    return page->minimumSizeHint().expandedTo(page->minimumSize());
}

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

void VideoWidget::setErrorMessage(const QString& message) {
    if (error_ == message)
        return;
    error_ = message;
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
    if (hasFrame_ && !error_.isEmpty()) {
        QFont errFont = font();
        errFont.setPointSizeF(errFont.pointSizeF() - 1.0);
        p.setFont(errFont);
        const QFontMetrics fm(errFont);
        const int bannerW = area.width() - 24;
        const QString text = fm.elidedText(error_, Qt::ElideRight, bannerW - 16);
        const int textW = fm.horizontalAdvance(text);
        const int bannerH = fm.height() + 8;
        const QRect banner(area.left() + 12, area.bottom() - bannerH - 12, qMin(bannerW, textW + 16), bannerH);
        p.setRenderHint(QPainter::Antialiasing, true);
        p.setPen(QPen(QColor(QStringLiteral("#ed4245")), 1));
        p.setBrush(QColor(34, 20, 22, 220));
        p.drawRoundedRect(banner, 4, 4);
        p.setPen(QColor(QStringLiteral("#ffd7d8")));
        p.drawText(banner.adjusted(8, 0, -8, 0), Qt::AlignVCenter | Qt::AlignLeft, text);
    }
    p.setRenderHint(QPainter::Antialiasing, true);
    p.setPen(QPen(theme_.border, 1));
    p.setBrush(Qt::NoBrush);
    p.drawRoundedRect(rect().adjusted(0, 0, -1, -1), 6, 6);
}
