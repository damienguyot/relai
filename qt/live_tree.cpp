#include "live_tree.h"
#include "qt_contract_generated.h"
#include "i18n.h"

#include <QAbstractItemDelegate>
#include <QAbstractItemView>
#include <QApplication>
#include <QFont>
#include <QFontMetrics>
#include <QIcon>
#include <QJsonArray>
#include <QJsonValue>
#include <QPainter>
#include <QRegularExpression>
#include <QStyle>
#include <QStyleOptionViewItem>
#include <QTreeView>

QSet<qulonglong> LiveTreeDelegate::liveClients;
QSet<QString> LiveTreeDelegate::liveStreamers;

namespace {

// Ancien format d'etat (sans clientId/streamer) : le libelle est
// "<nom du flux> - <streamer>" suivi eventuellement de " (N)".
QString streamerFromLabel(const QString& label) {
    QString s = label;
    static const QRegularExpression suffix(QStringLiteral(" \\(\\d+\\)$"));
    s.remove(suffix);
    const int sep = s.lastIndexOf(QStringLiteral(" - "));
    if (sep < 0)
        return QString();
    return s.mid(sep + 3).trimmed();
}

} // namespace

LiveTreeDelegate::LiveTreeDelegate(QAbstractItemDelegate* base, QTreeView* view, QObject* parent)
    : QStyledItemDelegate(parent), base_(base), view_(view) {}

QAbstractItemDelegate* LiveTreeDelegate::baseDelegate() const {
    return base_.data();
}

QString LiveTreeDelegate::badgeLabel() {
    return trText("En direct").toUpper();
}

QSize LiveTreeDelegate::sizeHint(const QStyleOptionViewItem& option, const QModelIndex& index) const {
    if (base_)
        return base_->sizeHint(option, index);
    return QStyledItemDelegate::sizeHint(option, index);
}

void LiveTreeDelegate::paint(QPainter* painter, const QStyleOptionViewItem& option, const QModelIndex& index) const {
    if (!isLiveClient(index)) {
        if (base_)
            base_->paint(painter, option, index);
        else
            QStyledItemDelegate::paint(painter, option, index);
        return;
    }
    QFont pillFont = option.font;
    pillFont.setBold(true);
    pillFont.setPixelSize(9);
    const QFontMetrics fm(pillFont);
    const QString badge = badgeLabel();
    const int pillW = fm.horizontalAdvance(badge) + 12;
    const int pillH = qMax(15, fm.height() + 3);
    const int gap = 10;

    // Fond de ligne complet (selection/survol) avant de peindre le contenu.
    QStyleOptionViewItem bgOpt = option;
    bgOpt.text.clear();
    bgOpt.icon = QIcon();
    QStyle* st = view_ ? view_->style() : QApplication::style();
    if (st) {
        painter->save();
        st->drawPrimitive(QStyle::PE_PanelItemViewItem, &bgOpt, painter, view_);
        painter->restore();
    }

    // Reserve la place de la pastille a droite sans deplacer icone ni pseudo.
    QStyleOptionViewItem opt = option;
    opt.rect.setRight(qMax(opt.rect.left(), opt.rect.right() - (pillW + gap)));
    if (base_)
        base_->paint(painter, opt, index);
    else
        QStyledItemDelegate::paint(painter, opt, index);

    // Calcule la fin du pseudo (elide comme le delegate de base si necessaire)
    // puis dessine la pastille juste apres, dans la place reservee a droite.
    QStyleOptionViewItem calcOpt = opt;
    initStyleOption(&calcOpt, index);
    QRect textRect;
    if (st)
        textRect = st->subElementRect(QStyle::SE_ItemViewItemText, &calcOpt, view_);
    int textLeft = textRect.isValid() ? textRect.left() : opt.rect.left();
    if (textLeft <= opt.rect.left()) {
        // Certains styles (dont Fusion) renvoient le rect complet pour
        // SE_ItemViewItemText : ajouter l'icone du client puis un petit espace
        // pour placer la pastille apres le pseudo, pas sur l'icone.
        int iconW = calcOpt.decorationSize.width();
        if (view_ && view_->iconSize().isValid() && view_->iconSize().width() > 0)
            iconW = view_->iconSize().width();
        if (iconW <= 0 && st)
            iconW = st->pixelMetric(QStyle::PM_SmallIconSize, &calcOpt, view_);
        if (iconW < 16)
            iconW = 16;
        textLeft += iconW + 4;
    }
    textRect.setLeft(textLeft);
    const QString text = calcOpt.text;
    const QFontMetrics textFm(calcOpt.font);
    const int available = qMax(0, opt.rect.right() - textLeft + 1);
    const QString shown = textFm.elidedText(text, Qt::ElideRight, available);
    const int textRight = textLeft + textFm.horizontalAdvance(shown);
    const int maxPillX = option.rect.right() - pillW - 1;
    const int pillX = qBound(option.rect.left() + 1, textRight + gap, qMax(option.rect.left() + 1, maxPillX));
    const QRect pill(pillX, option.rect.center().y() - pillH / 2 + 1, pillW, pillH);
    painter->save();
    painter->setRenderHint(QPainter::Antialiasing, true);
    painter->setPen(Qt::NoPen);
    painter->setBrush(QColor(229, 72, 77));
    painter->drawRoundedRect(QRectF(pill), pillH / 2.0, pillH / 2.0);
    painter->setPen(Qt::white);
    painter->setFont(pillFont);
    painter->drawText(pill, Qt::AlignCenter, badge);
    painter->restore();
}

bool LiveTreeDelegate::isLiveClient(const QModelIndex& index) {
    if (!index.isValid())
        return false;
    if (index.data(Qt::UserRole).toInt() != 2)
        return false; // 2 = client dans TreeModel TS3
    const qulonglong clid = index.data(Qt::UserRole + 1).toULongLong();
    if (clid != 0 && liveClients.contains(clid))
        return true;
    if (liveStreamers.isEmpty())
        return false;
    return liveStreamers.contains(index.data(Qt::DisplayRole).toString());
}

void LiveTreeDelegate::applyState(const QJsonObject& state) {
    QSet<qulonglong> live;
    QSet<QString> names;
    for (const QJsonValue& v : state.value(QLatin1String(qt_contract::kStreams)).toArray()) {
        const QJsonObject o = v.toObject();
        const int cid = o.value(QLatin1String(qt_contract::kClientId)).toInt(0);
        if (cid > 0)
            live.insert(static_cast<qulonglong>(cid));
        QString streamer = o.value(QLatin1String(qt_contract::kStreamer)).toString();
        if (streamer.isEmpty())
            streamer = streamerFromLabel(o.value(QLatin1String(qt_contract::kLabel)).toString());
        if (!streamer.isEmpty())
            names.insert(streamer);
    }
    if (state.value(QLatin1String(qt_contract::kPublishActive)).toBool()) {
        const int selfId = state.value(QLatin1String(qt_contract::kSelfClientId)).toInt(0);
        if (selfId > 0)
            live.insert(static_cast<qulonglong>(selfId));
    }
    if (live == liveClients && names == liveStreamers)
        return;
    liveClients = live;
    liveStreamers = names;
    refreshViews();
}

void LiveTreeDelegate::refreshViews() {
    for (QWidget* top : QApplication::topLevelWidgets()) {
        if (!top)
            continue;
        for (QTreeView* view : top->findChildren<QTreeView*>()) {
            if (!view || view->objectName() != QLatin1String("ServerTreeView"))
                continue;
            if (dynamic_cast<LiveTreeDelegate*>(view->itemDelegate()))
                view->viewport()->update();
        }
    }
}
