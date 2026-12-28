#include "source_tiles.h"

#include <QColor>
#include <QEvent>
#include <QPalette>
#include <QResizeEvent>
#include <QTimer>

#include "qt_shared.h"
#include "source_preview.h"

namespace {

constexpr int kPreviewIconRole = Qt::UserRole + 5;
constexpr int kPreviewKindRole = Qt::UserRole + 6;
constexpr int kPreviewRectRole = Qt::UserRole + 7;
constexpr int kPreviewTitleRole = Qt::UserRole + 8;
constexpr int kPreviewPlaceholderRole = Qt::UserRole + 9;

QString rgba(const QColor& color, int alpha) {
    return QStringLiteral("rgba(%1, %2, %3, %4)").arg(color.red()).arg(color.green()).arg(color.blue()).arg(alpha);
}

} // namespace

SourceListWidget::SourceListWidget(const QString& previewKind, QWidget* parent)
    : QListWidget(parent), previewKind_(previewKind), placeholderIcon_(preview::placeholder(previewKind)) {
    setSelectionMode(QAbstractItemView::SingleSelection);
    setAlternatingRowColors(false);
    setUniformItemSizes(false);
    setHorizontalScrollMode(QAbstractItemView::ScrollPerPixel);
    setVerticalScrollMode(QAbstractItemView::ScrollPerPixel);
}

QListWidgetItem* SourceListWidget::addSourceItem(const QString& label, const QString& kind, const QVariantMap& source,
                                                 const QRect& captureRect, const QString& windowTitle) {
    auto* item = new QListWidgetItem(label, this);
    item->setData(Qt::UserRole, kind);
    item->setData(Qt::UserRole + 1, source);
    item->setData(kPreviewKindRole, kind.isEmpty() ? previewKind_ : kind);
    item->setData(kPreviewRectRole, captureRect);
    item->setData(kPreviewTitleRole, windowTitle);
    item->setToolTip(label);
    item->setData(kPreviewIconRole, QVariant::fromValue(placeholderIcon_));
    if (tileMode_)
        applyItemIcon(item);
    return item;
}

QListWidgetItem* SourceListWidget::addPlaceholderItem(const QString& label) {
    auto* item = new QListWidgetItem(label, this);
    item->setFlags(Qt::NoItemFlags);
    item->setData(kPreviewKindRole, previewKind_);
    item->setData(kPreviewPlaceholderRole, true);
    item->setToolTip(label);
    item->setData(kPreviewIconRole, QVariant::fromValue(placeholderIcon_));
    if (tileMode_)
        applyItemIcon(item);
    return item;
}

void SourceListWidget::applyItemIcon(QListWidgetItem* item) {
    if (!item)
        return;
    const QIcon icon = item->data(kPreviewIconRole).value<QIcon>();
    item->setIcon(tileMode_ ? icon : QIcon());
}

void SourceListWidget::setTileMode(bool tiles) {
    if (tileMode_ == tiles && viewMode() == (tiles ? QListView::IconMode : QListView::ListMode))
        return;
    tileMode_ = tiles;
    if (tiles) {
        setViewMode(QListView::IconMode);
        setFlow(QListView::LeftToRight);
        setWrapping(true);
        setResizeMode(QListView::Adjust);
        setMovement(QListView::Static);
        setWordWrap(false);
        setTextElideMode(Qt::ElideRight);
        setHorizontalScrollBarPolicy(Qt::ScrollBarAlwaysOff);
        const QPalette pal = palette();
        const QColor text = pal.color(QPalette::WindowText);
        const QColor accent = pal.color(QPalette::Highlight);
        setStyleSheet(
            QStringLiteral("QListWidget { background: transparent; border: none; outline: 0; }"
                           "QListWidget::item { color: %1; border: 1px solid transparent;"
                           " border-radius: 8px; padding: 6px; }"
                           "QListWidget::item:hover { background: %2; border-color: %3; }"
                           "QListWidget::item:selected { background: %4; border-color: %5; color: %1; }")
                .arg(text.name(), rgba(text, 22), pal.color(QPalette::Mid).name(), rgba(accent, 62), accent.name()));
        for (int i = 0; i < count(); ++i)
            applyItemIcon(item(i));
        updateTileLayout();
    } else {
        setViewMode(QListView::ListMode);
        setFlow(QListView::TopToBottom);
        setWrapping(false);
        setResizeMode(QListView::Adjust);
        setSpacing(0);
        setIconSize(QSize(0, 0));
        setHorizontalScrollBarPolicy(Qt::ScrollBarAsNeeded);
        setStyleSheet(QString());
        for (int i = 0; i < count(); ++i)
            applyItemIcon(item(i));
    }
    viewport()->update();
}

void SourceListWidget::resizeEvent(QResizeEvent* event) {
    QListWidget::resizeEvent(event);
    if (tileMode_)
        updateTileLayout();
}

bool SourceListWidget::viewportEvent(QEvent* event) {
    const bool handled = QListWidget::viewportEvent(event);
    if (event->type() == QEvent::Resize && tileMode_)
        updateTileLayout();
    return handled;
}

void SourceListWidget::updateTileLayout() {
    if (!tileMode_)
        return;
    const int spacing = 4;
    setSpacing(spacing);
    int viewportWidth = viewport()->width();
    if (viewportWidth <= 0)
        viewportWidth = width();
    const int columns = 3;
    const int cellWidth = qMax(140, (viewportWidth - spacing * 2 * columns) / columns);
    const int iconWidth = qMax(96, cellWidth - 20);
    const int iconHeight = qMax(54, iconWidth * 9 / 16);
    const int cellHeight = iconHeight + 48;
    setGridSize(QSize(cellWidth, cellHeight));
    setIconSize(QSize(iconWidth, iconHeight));
}

void SourceListWidget::schedulePreviews() {
    // Les captures Win32 synchrones (PrintWindow/StretchBlt) peuvent bloquer le
    // thread GUI longtemps sur certaines fenetres : le pont E2E doit rester
    // reactif pendant le dialogue de partage.
    if (qtDebugMarker(QStringLiteral("test_e2e")))
        return;
    for (int i = 0; i < count(); ++i) {
        QListWidgetItem* it = item(i);
        if (!it || it->data(kPreviewPlaceholderRole).toBool())
            continue;
        QTimer::singleShot(15 + i * 10, this, [this, i]() { loadPreviewAt(i); });
    }
}

void SourceListWidget::loadPreviewAt(int index) {
    QListWidgetItem* it = item(index);
    if (!it || it->data(kPreviewPlaceholderRole).toBool())
        return;
    const QString kind = it->data(kPreviewKindRole).toString();
    QImage image;
    if (kind == QLatin1String("screen")) {
        image = preview::captureScreenRect(QRect());
    } else if (kind == QLatin1String("monitor")) {
        const QRect rect = it->data(kPreviewRectRole).toRect();
        if (rect.width() > 0 && rect.height() > 0)
            image = preview::captureScreenRect(rect);
    } else if (kind == QLatin1String("window")) {
        image = preview::captureWindowTitle(it->data(kPreviewTitleRole).toString());
    }
    if (image.isNull())
        return;
    const QIcon icon(preview::composePreview(image));
    it->setData(kPreviewIconRole, QVariant::fromValue(icon));
    if (tileMode_)
        it->setIcon(icon);
}
