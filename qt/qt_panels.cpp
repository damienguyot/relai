#include "qt_panels.h"
#include "qt_contract_generated.h"
#include "i18n.h"

#include <QApplication>
#include <QBoxLayout>
#include <QColor>
#include <QEvent>
#include <QHBoxLayout>
#include <QJsonObject>
#include <QPointer>
#include <QStackedWidget>
#include <QTabBar>
#include <QTimer>
#include <QTreeView>
#include <QVBoxLayout>
#include <QWidget>

#include "context_menu.h"
#include "live_tree.h"
#include "qt_diagnostics.h"
#include "qt_shared.h"
#include "stream_page.h"
#include "stream_tab_label.h"
#include "theme.h"
#include "toolbar_actions.h"

namespace {

class ContainerKeeper : public QObject {
public:
    ContainerKeeper(QWidget* container, QWidget* pane) : container_(container), pane_(pane) {}
    bool eventFilter(QObject* watched, QEvent* ev) override {
        if (watched == container_ && pane_ && (ev->type() == QEvent::Resize || ev->type() == QEvent::LayoutRequest)) {
            pane_->setGeometry(container_->rect());
            pane_->raise();
        }
        return false;
    }

private:
    QPointer<QWidget> container_;
    QPointer<QWidget> pane_;
};

// Panneau droit sans largeur minimale imposee au splitter TS3 : le contenu
// s'adapte (barres responsives) et se replie quand le panneau est etroit.
class PaneWidget : public QWidget {
public:
    explicit PaneWidget(QWidget* parent) : QWidget(parent) {}
    QSize minimumSizeHint() const override {
        const QSize base = QWidget::minimumSizeHint();
        return QSize(0, base.height());
    }
};

struct Injection {
    QPointer<QWidget> pane;
    QPointer<QWidget> infoFrame;
    QPointer<QWidget> container;
    QPointer<QBoxLayout> vbox;
    QPointer<QObject> eventFilter;
    QPointer<QTabBar> tabs;
    QPointer<StreamPageUi> streamPage;
    QPointer<QTreeView> treeView;
    QPointer<LiveTreeDelegate> treeDelegate;
    QPointer<QAbstractItemDelegate> baseTreeDelegate;
    QPointer<StreamContextMenu> contextMenu;
    int oldIndex = -1;
    int oldStretch = 0;
    bool inserted = false;
};

QList<Injection> s_injections;
QJsonObject s_state;
bool s_hasState = false;
bool s_treeDumped = false;
QString s_uiLanguage;

QWidget* findInfoFrame(QWidget* serverView) {
    const QList<QWidget*> children = serverView->findChildren<QWidget*>();
    for (QWidget* w : children) {
        if (w->objectName() == QLatin1String("InfoFrame"))
            return w;
    }
    return nullptr;
}

void applyStreamTabLabel(QTabBar* tabs, const QJsonObject& state) {
    if (!tabs || tabs->count() < 2)
        return;
    const QString version = state.value(QLatin1String(qt_contract::kPluginVersion)).toString();
    const QString latest = state.value(QLatin1String(qt_contract::kUpdateVersion)).toString();
    const bool showAlert = state.value(QLatin1String(qt_contract::kShowUpdateAlert)).toBool(true);
    tabs->setTabText(1, streamTabLabel(version, latest, showAlert));
    tabs->setTabTextColor(1, showAlert && !latest.isEmpty() ? QColor(240, 190, 0) : QColor());
}

bool injectServerView(QWidget* serverView) {
    if (!serverView)
        return false;
    if (serverView->findChild<QWidget*>("RelaiRightPaneInternal"))
        return true;
    QWidget* infoFrame = findInfoFrame(serverView);
    if (!infoFrame) {
        qtLog(QStringLiteral("ServerView sans InfoFrame"));
        return false;
    }
    QWidget* container = infoFrame->parentWidget();
    if (!container) {
        qtLog(QStringLiteral("InfoFrame sans parent"));
        return false;
    }
    QLayout* oldLayout = container->layout();
    qtLog(QStringLiteral("injection: ServerView=%1 InfoFrame=%2 container=%3 layout=%4 items=%5")
              .arg((quintptr)serverView, 0, 16)
              .arg((quintptr)infoFrame, 0, 16)
              .arg((quintptr)container, 0, 16)
              .arg(oldLayout ? qtClassName(oldLayout) : QStringLiteral("none"))
              .arg(oldLayout ? oldLayout->count() : -1));

    const Theme theme = resolveTheme(infoFrame, container);
    auto* pane = new PaneWidget(container);
    pane->setObjectName("RelaiRightPaneInternal");
    pane->setAttribute(Qt::WA_StyledBackground, true);
    // Les onglets gardent le style natif de TS3 (QSS du theme) : on ne
    // surcharge que les fonds et couleurs propres au panneau.
    pane->setStyleSheet(QStringLiteral("#RelaiRightPaneInternal { background: %1; }"
                                       "#relaiTabRow { background: %2; }")
                            .arg(theme.content.name(), theme.chrome.name()));

    auto* root = new QVBoxLayout(pane);
    root->setContentsMargins(0, 0, 0, 0);
    root->setSpacing(0);

    auto* tabRow = new QWidget(pane);
    tabRow->setObjectName("relaiTabRow");
    tabRow->setAttribute(Qt::WA_StyledBackground, true);
    auto* tabLay = new QHBoxLayout(tabRow);
    tabLay->setContentsMargins(0, 0, 0, 0);
    tabLay->setSpacing(0);

    auto* tabs = new QTabBar(tabRow);
    tabs->setObjectName("relaiTabBar");
    tabs->setExpanding(false);
    tabs->setDrawBase(false);
    tabs->setElideMode(Qt::ElideRight);
    tabs->setUsesScrollButtons(true);
    tabs->setIconSize(QSize(16, 16));
    tabLay->addWidget(tabs, 0);
    tabLay->addStretch(1);
    root->addWidget(tabRow);

    auto* stack = new QStackedWidget(pane);
    stack->setObjectName("relaiStack");
    root->addWidget(stack, 1);

    // Page Informations : heberge l'InfoFrame existant de TS3.
    auto* infoPage = new QWidget(stack);
    infoPage->setObjectName("RelaiInfoPage");
    auto* infoLay = new QVBoxLayout(infoPage);
    infoLay->setContentsMargins(0, 0, 0, 0);
    infoLay->setSpacing(0);
    infoLay->addWidget(infoFrame);
    infoFrame->show();
    stack->addWidget(infoPage);

    StreamPageUi* streamUi = createStreamPage(stack, theme);
    stack->addWidget(streamUi->page());
    s_uiLanguage = i18n::activeLanguage();

    tabs->addTab(makeTabIcon("info", theme), trText("Informations"));
    tabs->addTab(makeTabIcon("stream", theme), trText("Stream"));
    applyStreamTabLabel(tabs, s_hasState ? s_state : QJsonObject());
    QObject::connect(tabs, &QTabBar::currentChanged, stack, [stack](int idx) {
        if (idx >= 0 && idx < stack->count())
            stack->setCurrentIndex(idx);
    });
    stack->setCurrentIndex(0);
    if (s_hasState)
        updateStreamPage(streamUi, s_state);

    // Retire InfoFrame de l'ancien layout et insere notre panneau a sa place.
    bool inserted = false;
    int origIdx = -1;
    int origStretch = 0;
    ContainerKeeper* keeper = nullptr;
    if (oldLayout) {
        int previewIdx = -1;
        for (int i = 0; i < oldLayout->count(); ++i) {
            QLayoutItem* item = oldLayout->itemAt(i);
            if (!item)
                continue;
            if (item->widget() == infoFrame) {
                origIdx = i;
                if (auto* box = qobject_cast<QBoxLayout*>(oldLayout))
                    origStretch = box->stretch(i);
            } else if (item->widget() && item->widget()->objectName() == QLatin1String("PreviewWidget")) {
                previewIdx = i;
            }
        }
        // InfoFrame peut avoir ete laisse hors layout par une injection precedente :
        // on retombe a sa place logique (avant l'apercu, sinon en fin de layout).
        if (origIdx < 0)
            origIdx = previewIdx >= 0 ? previewIdx : oldLayout->count();
        if (origIdx >= 0) {
            oldLayout->removeWidget(infoFrame);
            if (auto* box = qobject_cast<QBoxLayout*>(oldLayout)) {
                box->insertWidget(origIdx, pane, origStretch);
                inserted = true;
                qtLog(QStringLiteral("injection: QBoxLayout index=%1 stretch=%2").arg(origIdx).arg(origStretch));
            }
        }
    }
    if (!inserted) {
        pane->setParent(container);
        pane->setGeometry(container->rect());
        pane->raise();
        keeper = new ContainerKeeper(container, pane);
        container->installEventFilter(keeper);
        qtLog(QStringLiteral("injection: overlay fallback"));
    }
    Injection inj;
    inj.pane = pane;
    inj.infoFrame = infoFrame;
    inj.container = container;
    inj.vbox = inserted ? qobject_cast<QBoxLayout*>(oldLayout) : nullptr;
    inj.oldIndex = origIdx;
    inj.oldStretch = origStretch;
    inj.inserted = inserted;
    inj.eventFilter = keeper;
    inj.tabs = tabs;
    inj.streamPage = streamUi;

    // Pastille LIVE : enveloppe le delegate TS3 de l'arbre des canaux.
    QTreeView* treeView = serverView->findChild<QTreeView*>(QStringLiteral("ServerTreeView"));
    if (treeView && treeView->itemDelegate() && !dynamic_cast<LiveTreeDelegate*>(treeView->itemDelegate())) {
        QAbstractItemDelegate* base = treeView->itemDelegate();
        auto* delegate = new LiveTreeDelegate(base, treeView, treeView);
        treeView->setItemDelegate(delegate);
        inj.treeView = treeView;
        inj.treeDelegate = delegate;
        inj.baseTreeDelegate = base;
    }
    if (treeView) {
        auto* contextMenu = new StreamContextMenu(treeView, treeView);
        contextMenu->setState(s_hasState ? s_state : QJsonObject());
        inj.contextMenu = contextMenu;
    }

    s_injections.append(inj);
    pane->show();
    qtScheduleDiagnosticCaptures(pane, stack);
    return true;
}

} // namespace

void qtInjectPanels() {
    if (!qApp)
        return;
    if (!s_treeDumped && qtDebugMarker(QStringLiteral("qt_probe"))) {
        s_treeDumped = true;
        qtDumpTreeTo(qtDataDir() + "/qt_tree.txt");
        qtLog(QStringLiteral("arbre Qt dumpe"));
    }
    const QList<QWidget*> all = QApplication::allWidgets();
    for (QWidget* w : all) {
        if (!w)
            continue;
        if (qtClassName(w) == QLatin1String("ServerView"))
            injectServerView(w);
    }
    if (s_hasState)
        LiveTreeDelegate::applyState(s_state);
    qtToolbarEnsure(qtFindMainWindow());
}

void qtApplyStateToPanels(const QJsonObject& state) {
    if (state.contains(QLatin1String(qt_contract::kLanguage))) {
        i18n::setPreference(state.value(QLatin1String(qt_contract::kLanguage)).toString(QStringLiteral("auto")));
        if (!s_injections.isEmpty() && i18n::activeLanguage() != s_uiLanguage) {
            const QJsonObject saved = state;
            qtShutdownPanels();
            s_state = saved;
            s_hasState = true;
            const QList<QWidget*> all = QApplication::allWidgets();
            for (QWidget* w : all) {
                if (w && qtClassName(w) == QLatin1String("ServerView"))
                    injectServerView(w);
            }
            LiveTreeDelegate::applyState(s_state);
            qtToolbarSetState(saved);
            return;
        }
    }
    s_state = state;
    s_hasState = true;
    qtToolbarSetState(state);
    for (const Injection& inj : s_injections) {
        if (inj.tabs)
            applyStreamTabLabel(inj.tabs, state);
        if (inj.streamPage)
            updateStreamPage(inj.streamPage, state);
        if (inj.contextMenu)
            inj.contextMenu->setState(state);
    }
    LiveTreeDelegate::applyState(state);
}

void qtApplyFrameToPanels(const QImage& image) {
    if (!s_hasState || s_state.value(QLatin1String(qt_contract::kViewingId)).toString().isEmpty())
        return;
    for (const Injection& inj : s_injections) {
        if (inj.streamPage)
            setStreamPageFrame(inj.streamPage, image);
    }
}

void qtShowPanelTab(const QString& tab) {
    const int index = tab == QLatin1String("stream") ? 1 : 0;
    for (const Injection& inj : s_injections) {
        if (inj.tabs)
            inj.tabs->setCurrentIndex(index);
    }
    if (QWidget* w = qtFindMainWindow()) {
        w->raise();
        w->activateWindow();
    }
}

void qtFocusStreamViewer() {
    qtShowPanelTab(QStringLiteral("stream"));
}

void qtCloseStreamTab(const QString& id) {
    for (const Injection& inj : s_injections) {
        if (inj.streamPage)
            inj.streamPage->closeStreamTabById(id);
    }
}

void qtShutdownPanels() {
    const QList<Injection> list = s_injections;
    s_injections.clear();
    for (const Injection& inj : list) {
        if (inj.contextMenu)
            delete inj.contextMenu.data();
        if (inj.treeView && inj.treeDelegate) {
            if (inj.treeView->itemDelegate() == inj.treeDelegate.data() && inj.baseTreeDelegate) {
                inj.treeView->setItemDelegate(inj.baseTreeDelegate.data());
            }
            delete inj.treeDelegate.data();
        }
        QWidget* pane = inj.pane.data();
        QWidget* info = inj.infoFrame.data();
        QWidget* container = inj.container.data();
        if (inj.eventFilter) {
            if (container)
                container->removeEventFilter(inj.eventFilter);
            delete inj.eventFilter;
        }
        if (info) {
            if (QWidget* oldParent = info->parentWidget()) {
                if (QLayout* pl = oldParent->layout())
                    pl->removeWidget(info);
            }
            if (container)
                info->setParent(container);
            info->show();
        }
        if (inj.vbox && pane)
            inj.vbox->removeWidget(pane);
        if (inj.vbox && info && inj.oldIndex >= 0) {
            inj.vbox->insertWidget(inj.oldIndex, info, inj.oldStretch);
        }
        if (!inj.inserted && container) {
            if (QLayout* lay = container->layout())
                lay->activate();
        }
        if (pane)
            delete pane;
    }
    s_state = QJsonObject();
    s_hasState = false;
}
