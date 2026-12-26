#pragma once

#include <QJsonObject>
#include <QModelIndex>
#include <QPointer>
#include <QSet>
#include <QSize>
#include <QString>
#include <QStyledItemDelegate>

class QAbstractItemDelegate;
class QPainter;
class QStyleOptionViewItem;
class QTreeView;

// Pastille de direct dans ServerTreeView : enveloppe le delegate TS3 et dessine
// la pastille au libelle traduit a droite du pseudo du client en direct (sans
// deplacer icone/pseudo).
// L'etat provient du document JSON pousse par Go (streams[].clientId / streamer).
class LiveTreeDelegate : public QStyledItemDelegate {
public:
    LiveTreeDelegate(QAbstractItemDelegate* base, QTreeView* view, QObject* parent);

    // Libelle de la pastille dans la langue active, en majuscules
    // ("EN DIRECT" en FR, "LIVE" en EN, traduit pour les autres packs).
    static QString badgeLabel();

    static void applyState(const QJsonObject& state);

    QAbstractItemDelegate* baseDelegate() const;
    QSize sizeHint(const QStyleOptionViewItem& option, const QModelIndex& index) const override;
    void paint(QPainter* painter, const QStyleOptionViewItem& option, const QModelIndex& index) const override;

private:
    static bool isLiveClient(const QModelIndex& index);
    static void refreshViews();

    QPointer<QAbstractItemDelegate> base_;
    QPointer<QTreeView> view_;
    static QSet<qulonglong> liveClients;
    static QSet<QString> liveStreamers;
};
