// Test headless du menu contextuel client : labels selon accessibilite/etat,
// injection dans un QMenu (comme le menu clic-droit TS3) et actions Go/Qt.
#include "context_menu.h"
#include "i18n.h"
#include "live_tree.h"

#include <QAction>
#include <QApplication>
#include <QContextMenuEvent>
#include <QEventLoop>
#include <QImage>
#include <QJsonArray>
#include <QJsonObject>
#include <QMenu>
#include <QPainter>
#include <QStandardItemModel>
#include <QStyledItemDelegate>
#include <QTimer>
#include <QTreeView>

#include <climits>
#include <cstdio>
#include <initializer_list>

namespace {

QStringList g_commands;
QList<QJsonObject> g_payloads;
int g_focusCount = 0;
QStringList g_closedTabs;
int failures = 0;

void check(bool cond, const char* label) {
    if (cond) {
        std::printf("OK %s\n", label);
    } else {
        std::printf("FAIL %s\n", label);
        ++failures;
    }
}

void resetCalls() {
    g_commands.clear();
    g_payloads.clear();
    g_focusCount = 0;
    g_closedTabs.clear();
}

// Evite QList::operator== de Qt 5.15.2, qui reference stdext sur MSVC 2022.
bool sameStrings(const QStringList& list, std::initializer_list<QString> expected) {
    if (list.size() != static_cast<int>(expected.size()))
        return false;
    int i = 0;
    for (const QString& s : expected) {
        if (list.at(i++) != s)
            return false;
    }
    return true;
}

QJsonObject makeStream(const QString& id, int clid, const QString& streamer, int access) {
    return QJsonObject{{QStringLiteral("id"), id},
                       {QStringLiteral("label"), QStringLiteral("Flux - ") + streamer},
                       {QStringLiteral("clientId"), clid},
                       {QStringLiteral("streamer"), streamer},
                       {QStringLiteral("accessibility"), access}};
}

QJsonObject makeState(const QString& viewingId, const QJsonArray& streams) {
    return QJsonObject{{QStringLiteral("connected"), true},
                       {QStringLiteral("viewingId"), viewingId},
                       {QStringLiteral("streams"), streams}};
}

} // namespace

QString qtCommand(const QString& cmd, const QJsonObject& payload) {
    g_commands.append(cmd);
    g_payloads.append(payload);
    return QStringLiteral("{}");
}
void qtFocusStreamViewer() {
    ++g_focusCount;
}
void qtCloseStreamTab(const QString& id) {
    g_closedTabs.append(id);
}

int main(int argc, char** argv) {
    qputenv("QT_QPA_PLATFORM", "offscreen");
    QApplication app(argc, argv);
    i18n::setPreference(QStringLiteral("fr"));
    QApplication::setStyle(QStringLiteral("Fusion"));

    check(LiveTreeDelegate::badgeLabel() == QStringLiteral("EN DIRECT"), "libelle pastille FR = EN DIRECT");
    i18n::setPreference(QStringLiteral("en"));
    check(LiveTreeDelegate::badgeLabel() == QStringLiteral("LIVE"), "libelle pastille EN = LIVE");
    i18n::setPreference(QStringLiteral("es"));
    check(LiveTreeDelegate::badgeLabel() == QString::fromUtf8("EN DIRECTO"), "libelle pastille ES = EN DIRECTO");
    i18n::setPreference(QStringLiteral("zh"));
    check(LiveTreeDelegate::badgeLabel() == QString::fromUtf8("直播中"), "libelle pastille ZH = 直播中");
    i18n::setPreference(QStringLiteral("ru"));
    check(LiveTreeDelegate::badgeLabel() == QString::fromUtf8("В ЭФИРЕ"), "libelle pastille RU = В ЭФИРЕ");
    i18n::setPreference(QStringLiteral("fr"));

    const QJsonObject pub = makeStream(QStringLiteral("st-pub"), 25, QStringLiteral("alice"), 1);
    const QJsonObject priv = makeStream(QStringLiteral("st-priv"), 26, QStringLiteral("bob"), 3);
    const QJsonObject state = makeState(QString(), QJsonArray{pub, priv});

    check(StreamContextMenu::actionLabel(state, pub) == QStringLiteral("Regarder le stream"),
          "flux public : Regarder le stream");
    check(StreamContextMenu::actionLabel(state, priv) == QStringLiteral("Demander pour regarder le stream"),
          "flux prive : Demander pour regarder le stream");
    const QJsonObject viewing = makeState(QStringLiteral("st-pub"), QJsonArray{pub, priv});
    check(StreamContextMenu::actionLabel(viewing, pub) == QStringLiteral("Arrêter de regarder le stream"),
          "flux en cours : Arreter de regarder le stream");
    const QJsonObject byId = StreamContextMenu::streamForClient(state, 25, QStringLiteral("alice"));
    check(byId.value(QStringLiteral("id")).toString() == QStringLiteral("st-pub"), "resolution flux par clientId");
    const QJsonObject byName = StreamContextMenu::streamForClient(state, 0, QStringLiteral("bob"));
    check(byName.value(QStringLiteral("id")).toString() == QStringLiteral("st-priv"),
          "resolution flux par pseudo (repli)");

    // Watch public : action en tete, separateur, action native conservee.
    resetCalls();
    QMenu menu;
    menu.addAction(QStringLiteral("native"));
    StreamContextMenu::addActionsToMenu(&menu, state, pub);
    QList<QAction*> actions = menu.actions();
    check(actions.size() == 3 && actions[0]->text() == QStringLiteral("Regarder le stream") &&
              actions[1]->isSeparator() && actions[2]->text() == QStringLiteral("native"),
          "action Regarder inseree en tete avec separateur");
    if (!actions.isEmpty())
        actions[0]->trigger();
    check(sameStrings(g_commands, {QStringLiteral("watch")}) && g_focusCount == 1 &&
              g_payloads.value(0).value(QStringLiteral("id")).toString() == QStringLiteral("st-pub") &&
              g_closedTabs.isEmpty(),
          "Regarder : watch + focus viewer");

    // Demander prive : watch + focus viewer.
    resetCalls();
    QMenu menuPriv;
    menuPriv.addAction(QStringLiteral("native"));
    StreamContextMenu::addActionsToMenu(&menuPriv, state, priv);
    check(!menuPriv.actions().isEmpty() &&
              menuPriv.actions()[0]->text() == QStringLiteral("Demander pour regarder le stream"),
          "action Demander pour flux prive");
    if (!menuPriv.actions().isEmpty())
        menuPriv.actions()[0]->trigger();
    check(sameStrings(g_commands, {QStringLiteral("watch")}) && g_focusCount == 1 &&
              g_payloads.value(0).value(QStringLiteral("id")).toString() == QStringLiteral("st-priv"),
          "Demander : watch + focus viewer");

    // Arreter de regarder : leave + fermeture de l'onglet viewer, sans focus.
    resetCalls();
    QMenu menuStop;
    menuStop.addAction(QStringLiteral("native"));
    StreamContextMenu::addActionsToMenu(&menuStop, viewing, pub);
    check(!menuStop.actions().isEmpty() &&
              menuStop.actions()[0]->text() == QStringLiteral("Arrêter de regarder le stream"),
          "action Arreter pour flux regarde");
    if (!menuStop.actions().isEmpty())
        menuStop.actions()[0]->trigger();
    check(sameStrings(g_commands, {QStringLiteral("leave")}) && g_focusCount == 0 &&
              sameStrings(g_closedTabs, {QStringLiteral("st-pub")}),
          "Arreter : leave + fermeture onglet");

    // Double injection sur un menu reutilise : une seule action ajoutee.
    StreamContextMenu::addActionsToMenu(&menu, state, pub);
    int owned = 0;
    for (QAction* a : menu.actions()) {
        if (a->property("relaiStreamContext").toBool())
            ++owned;
    }
    check(owned == 2, "re-injection sans doublon (action + separateur)");

    // Integration event filter + menu popup : clic droit sur un client streameur.
    QStandardItemModel model(1, 1);
    auto* item = new QStandardItem(QStringLiteral("alice"));
    item->setData(2, Qt::UserRole);
    item->setData(QVariant::fromValue<quint64>(25), Qt::UserRole + 1);
    model.setItem(0, 0, item);
    QTreeView view;
    view.setModel(&model);
    view.resize(320, 120);
    view.show();
    QCoreApplication::processEvents();
    StreamContextMenu controller(&view);
    controller.setState(state);
    QMenu nativeMenu;
    nativeMenu.addAction(QStringLiteral("native"));
    const QPoint rowCenter = view.visualRect(model.index(0, 0)).center();
    nativeMenu.popup(view.viewport()->mapToGlobal(rowCenter));
    QContextMenuEvent ce(QContextMenuEvent::Mouse, rowCenter, view.viewport()->mapToGlobal(rowCenter));
    QApplication::sendEvent(view.viewport(), &ce);
    QEventLoop loop;
    QTimer::singleShot(80, &loop, &QEventLoop::quit);
    loop.exec();
    bool injected = false;
    for (QAction* a : nativeMenu.actions()) {
        if (a->text() == QStringLiteral("Regarder le stream"))
            injected = true;
    }
    check(injected, "menu contextuel TS3 simule recoit l'action au clic droit");
    nativeMenu.close();

    // Pastille LIVE : dessinee a droite du pseudo (apres icone + prenom).
    {
        QStandardItemModel liveModel(1, 1);
        auto* liveItem = new QStandardItem(QStringLiteral("alice"));
        QPixmap iconPix(16, 16);
        iconPix.fill(QColor(30, 120, 200));
        liveItem->setIcon(QIcon(iconPix));
        liveItem->setData(2, Qt::UserRole);
        liveItem->setData(QVariant::fromValue<quint64>(25), Qt::UserRole + 1);
        liveModel.setItem(0, 0, liveItem);
        QFont testFont = QApplication::font();
        testFont.setPixelSize(14);
        QTreeView liveView;
        liveView.setFont(testFont);
        liveView.setIconSize(QSize(16, 16));
        liveView.setModel(&liveModel);
        LiveTreeDelegate::applyState(state);
        auto* delegate = new LiveTreeDelegate(new QStyledItemDelegate(&liveView), &liveView, &liveView);
        liveView.setItemDelegate(delegate);
        QStyleOptionViewItem opt;
        opt.initFrom(&liveView);
        opt.widget = &liveView;
        opt.rect = QRect(0, 0, 320, 30);
        opt.font = testFont;
        opt.state = QStyle::State_Enabled;
        QImage liveImg(320, 30, QImage::Format_ARGB32);
        liveImg.fill(Qt::white);
        {
            QPainter p(&liveImg);
            delegate->paint(&p, opt, liveModel.index(0, 0));
        }
        int pillLeft = INT_MAX;
        int pillRight = -1;
        for (int y = 0; y < liveImg.height(); ++y) {
            for (int x = 0; x < liveImg.width(); ++x) {
                const QColor c = liveImg.pixelColor(x, y);
                if (c.red() > 180 && c.green() < 140 && c.blue() < 140) {
                    pillLeft = qMin(pillLeft, x);
                    pillRight = qMax(pillRight, x);
                }
            }
        }
        const int textAdvance = QFontMetrics(testFont).horizontalAdvance(QStringLiteral("alice"));
        check(pillLeft > textAdvance + 28 && pillRight < liveImg.width(),
              "pastille de direct a droite du pseudo avec marge suffisante");

        // Le client local en publication n'est pas dans streams : clientId
        // propre + publishActive doivent aussi afficher la pastille.
        LiveTreeDelegate::applyState(QJsonObject{{QStringLiteral("publishActive"), true},
                                                 {QStringLiteral("selfClientId"), 25},
                                                 {QStringLiteral("streams"), QJsonArray{}}});
        liveImg.fill(Qt::white);
        {
            QPainter p(&liveImg);
            delegate->paint(&p, opt, liveModel.index(0, 0));
        }
        bool selfPill = false;
        for (int y = 0; y < liveImg.height() && !selfPill; ++y) {
            for (int x = 0; x < liveImg.width(); ++x) {
                const QColor c = liveImg.pixelColor(x, y);
                if (c.red() > 180 && c.green() < 140 && c.blue() < 140) {
                    selfPill = true;
                    break;
                }
            }
        }
        check(selfPill, "pastille de direct sur le client local pendant la publication");
        LiveTreeDelegate::applyState(QJsonObject());
    }

    std::printf("RESULT failures=%d\n", failures);
    return failures ? 1 : 0;
}
