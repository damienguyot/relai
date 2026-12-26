#pragma once

#include <QJsonObject>
#include <QObject>
#include <QPointer>
#include <QString>

class QMenu;
class QTreeView;

// Ajoute au menu contextuel d'un client de l'arbre TS3 les actions de
// visionnage de son flux actif (Regarder / Demander / Arreter de regarder)
// selon l'accessibilite du flux et l'etat de visionnage courant.
class StreamContextMenu : public QObject {
public:
    explicit StreamContextMenu(QTreeView* view, QObject* parent = nullptr);
    ~StreamContextMenu() override;

    void setState(const QJsonObject& state);
    bool eventFilter(QObject* watched, QEvent* event) override;

    static QJsonObject streamForClient(const QJsonObject& state, quint64 clientId, const QString& displayName);
    static QString actionLabel(const QJsonObject& state, const QJsonObject& stream);
    static void addActionsToMenu(QMenu* menu, const QJsonObject& state, const QJsonObject& stream);

private:
    void scheduleInjectToActiveMenu();
    void injectToActiveMenu();

    QPointer<QTreeView> view_;
    QJsonObject state_;
    QJsonObject pendingStream_;
    quint64 requestSeq_ = 0;
    int retries_ = 0;
};
