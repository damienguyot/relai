#include "stream_page.h"
#include "qt_contract_generated.h"
#include "i18n.h"

#include <QHBoxLayout>
#include <QJsonArray>
#include <QJsonDocument>
#include <QLabel>
#include <QListWidget>
#include <QPushButton>
#include <QSignalBlocker>
#include <QStackedWidget>
#include <QTabBar>
#include <QVBoxLayout>

#include "qt_shared.h"
#include "stream_actions.h"
#include "viewer_menu.h"

// ---------------------------------------------------------------------------
// StreamPageUi : onglet Stream (entete partage + sous-onglets liste/players).

StreamPageUi::StreamPageUi(QWidget* parent, const Theme& theme) : QObject(parent), theme_(theme), fullscreen_(this) {
    page_ = buildPage(parent);
    setParent(page_);
}

StreamPageUi::~StreamPageUi() {
    fullscreen_.exit(false);
    if (videoInfoWindow_) {
        delete videoInfoWindow_.data();
        videoInfoWindow_.clear();
    }
}

QWidget* StreamPageUi::buildPage(QWidget* parent) {
    auto* page = new QWidget(parent);
    page->setObjectName("RelaiStreamPage");
    page->setAttribute(Qt::WA_StyledBackground, true);
    page->setStyleSheet(QStringLiteral("#RelaiStreamPage { background: %1; }"
                                       "#relaiStreamContent { background: %1; }"
                                       "#relaiMyStreamPage { background: %1; }"
                                       "#relaiStreamTabRow { background: %1; border-bottom: 1px solid %4; }"
                                       "#relaiStreamSection { color: %2; font-size: 10pt; font-weight: 600; }"
                                       "#relaiStreamMuted { color: %3; font-size: 9pt; }")
                            .arg(theme_.content.name(), theme_.text.name(), theme_.muted.name(), theme_.border.name()));

    auto* root = new QVBoxLayout(page);
    root->setContentsMargins(0, 0, 0, 0);
    root->setSpacing(0);

    // Ligne d'onglets : liste/players a gauche, statut et controles de partage
    // alignes a droite sur la meme ligne.
    auto* tabRow = new QWidget(page);
    tabRow->setObjectName("relaiStreamTabRow");
    tabRow->setAttribute(Qt::WA_StyledBackground, true);
    auto* tabLay = new QHBoxLayout(tabRow);
    tabLay->setContentsMargins(12, 4, 12, 4);
    tabLay->setSpacing(8);
    tabs_ = new QTabBar(tabRow);
    tabs_->setObjectName("relaiStreamTabBar");
    tabs_->setExpanding(false);
    tabs_->setDrawBase(false);
    tabs_->setElideMode(Qt::ElideNone);
    tabs_->setUsesScrollButtons(true);
    tabs_->setTabsClosable(true);
    tabs_->setIconSize(QSize(16, 16));
    tabs_->addTab(trText("Liste des streams"));
    tabs_->setTabButton(0, QTabBar::RightSide, nullptr);
    tabLay->addWidget(tabs_, 1);

    publishStatusLabel_ = new QLabel(tabRow);
    publishStatusLabel_->setObjectName("relaiStreamMuted");
    publishStatusLabel_->setTextFormat(Qt::PlainText);
    publishStatusLabel_->hide();
    shareBtn_ = new QPushButton(trText("Commencer un stream"), tabRow);
    shareBtn_->setObjectName(QStringLiteral("relaiShareButton"));
    pauseBtn_ = new QPushButton(trText("Mettre le stream en pause"), tabRow);
    pauseBtn_->setObjectName(QStringLiteral("relaiPauseButton"));
    stopBtn_ = new QPushButton(trText("Arrêter le stream"), tabRow);
    stopBtn_->setObjectName(QStringLiteral("relaiStopButton"));
    pauseBtn_->hide();
    stopBtn_->hide();
    stopBtn_->setStyleSheet(
        QStringLiteral("QPushButton { background-color: #ed4245; color: #ffffff; border: 1px solid #ed4245;"
                       " border-radius: 4px; font-weight: 600; }"
                       "QPushButton:hover { background-color: #c93b3e; border-color: #c93b3e; }"
                       "QPushButton:pressed { background-color: #a52a2d; border-color: #a52a2d; }"
                       "QPushButton:disabled { background-color: #5a2a2c; color: #d9b3b4; border-color: #5a2a2c; }"));
    optionsBtn_ = new QPushButton(trText("Réglages..."), tabRow);
    optionsBtn_->setObjectName(QStringLiteral("relaiOptionsButton"));
    int controlHeight = 0;
    for (QPushButton* b : {shareBtn_.data(), pauseBtn_.data(), stopBtn_.data(), optionsBtn_.data()}) {
        if (b) {
            b->setCursor(Qt::PointingHandCursor);
            b->ensurePolished();
            controlHeight = qMax(controlHeight, b->sizeHint().height());
        }
    }
    for (QPushButton* b : {shareBtn_.data(), pauseBtn_.data(), stopBtn_.data(), optionsBtn_.data()}) {
        if (b && controlHeight > 0)
            b->setFixedHeight(controlHeight);
    }
    tabLay->addWidget(publishStatusLabel_, 0, Qt::AlignVCenter);
    tabLay->addWidget(shareBtn_, 0, Qt::AlignVCenter);
    tabLay->addWidget(pauseBtn_, 0, Qt::AlignVCenter);
    tabLay->addWidget(stopBtn_, 0, Qt::AlignVCenter);
    tabLay->addWidget(optionsBtn_, 0, Qt::AlignVCenter);
    root->addWidget(tabRow);

    stack_ = new ActivePageStack(page);
    stack_->setObjectName("relaiStreamStack");
    root->addWidget(stack_, 1);

    listPage_ = buildListPage(stack_);
    stack_->addWidget(listPage_);
    stack_->setCurrentWidget(listPage_);

    // Volume : envoi differe pendant le glissement (commun a tous les players).
    volumeTimer_ = new QTimer(this);
    volumeTimer_->setSingleShot(true);
    volumeTimer_->setInterval(220);
    connect(volumeTimer_, &QTimer::timeout, this, [this]() {
        sendCommand(QLatin1String(qt_contract::kCmdSetVolume),
                    QJsonObject{{QLatin1String(qt_contract::kVolume), pendingVolume_}});
    });

    connect(tabs_, &QTabBar::currentChanged, this, [this](int idx) {
        if (updatingTabs_)
            return;
        if (idx <= 0) {
            if (stack_ && listPage_)
                stack_->setCurrentWidget(listPage_);
            return;
        }
        if (myStreamTabVisible() && idx == 1) {
            if (stack_ && myStreamPage_)
                stack_->setCurrentWidget(myStreamPage_);
            return;
        }
        const QString id = idAtTab(idx);
        if (StreamTab* t = findStreamTab(id)) {
            if (t->page)
                stack_->setCurrentWidget(t->page);
        }
        if (!id.isEmpty() && state_.value(QLatin1String(qt_contract::kConnected)).toBool() &&
            id != state_.value(QLatin1String(qt_contract::kViewingId)).toString()) {
            sendCommand(QLatin1String(qt_contract::kCmdWatch), QJsonObject{{QLatin1String(qt_contract::kId), id}});
        }
    });
    connect(tabs_, &QTabBar::tabCloseRequested, this, [this](int idx) { closeStreamTab(idx, true); });

    myStreamApplyTimer_ = new QTimer(this);
    myStreamApplyTimer_->setSingleShot(true);
    myStreamApplyTimer_->setInterval(300);
    connect(myStreamApplyTimer_, &QTimer::timeout, this, [this]() { applyMyStreamSettings(); });

    connect(shareBtn_, &QPushButton::clicked, this, [this]() { openShareDialog(); });
    connect(pauseBtn_, &QPushButton::clicked, this,
            [this]() { sendCommand(QLatin1String(qt_contract::kCmdTogglePause)); });
    connect(stopBtn_, &QPushButton::clicked, this,
            [this]() { sendCommand(QLatin1String(qt_contract::kCmdStopShare)); });
    connect(optionsBtn_, &QPushButton::clicked, this, [this]() { openOptionsDialog(); });

    updating_ = true;
    return page;
}

QWidget* StreamPageUi::buildListPage(QWidget* parent) {
    auto* scroll = new ScrollPage(parent);
    scroll->setObjectName(QStringLiteral("relaiStreamContent"));
    scroll->setAttribute(Qt::WA_StyledBackground, true);
    auto* page = new QWidget;
    page->setObjectName(QStringLiteral("relaiStreamListContent"));
    auto* lay = new QVBoxLayout(page);
    lay->setContentsMargins(16, 14, 16, 16);
    lay->setSpacing(10);

    auto* streamsHeader = new QHBoxLayout();
    auto* streamsTitle = new QLabel(trText("Flux disponibles"), page);
    streamsTitle->setObjectName("relaiStreamSection");
    streamsCountLabel_ = new QLabel(QStringLiteral("0"), page);
    streamsCountLabel_->setObjectName("relaiStreamMuted");
    streamsHeader->addWidget(streamsTitle);
    streamsHeader->addStretch(1);
    streamsHeader->addWidget(streamsCountLabel_);
    lay->addLayout(streamsHeader);

    streamList_ = new QListWidget(page);
    streamList_->setObjectName("relaiStreamList");
    streamList_->setSelectionMode(QAbstractItemView::SingleSelection);
    streamList_->setMinimumHeight(90);
    streamList_->setAlternatingRowColors(false);
    lay->addWidget(streamList_, 1);

    auto* watchRow = new QHBoxLayout();
    watchRow->setSpacing(8);
    watchBtn_ = new QPushButton(trText("Regarder"), page);
    watchBtn_->setObjectName(QStringLiteral("relaiWatchButton"));
    leaveBtn_ = new QPushButton(trText("Quitter"), page);
    leaveBtn_->setObjectName(QStringLiteral("relaiLeaveButton"));
    watchRow->addWidget(watchBtn_);
    watchRow->addWidget(leaveBtn_);
    watchRow->addStretch(1);
    lay->addLayout(watchRow);

    // Demandes de visionnage
    auto* reqSection = new QWidget(page);
    auto* reqLay = new QVBoxLayout(reqSection);
    reqLay->setContentsMargins(0, 0, 0, 0);
    reqLay->setSpacing(10);
    auto* reqHeader = new QHBoxLayout();
    auto* reqTitle = new QLabel(trText("Demandes de visionnage"), reqSection);
    reqTitle->setObjectName("relaiStreamSection");
    requestsCountLabel_ = new QLabel(QStringLiteral("0"), reqSection);
    requestsCountLabel_->setObjectName("relaiStreamMuted");
    reqHeader->addWidget(reqTitle);
    reqHeader->addStretch(1);
    reqHeader->addWidget(requestsCountLabel_);
    reqLay->addLayout(reqHeader);
    reqList_ = new QListWidget(reqSection);
    reqList_->setObjectName("relaiReqList");
    reqList_->setSelectionMode(QAbstractItemView::SingleSelection);
    reqList_->setMinimumHeight(54);
    reqList_->setMaximumHeight(120);
    reqList_->setAlternatingRowColors(false);
    reqLay->addWidget(reqList_);
    auto* reqRow = new QHBoxLayout();
    reqRow->setSpacing(8);
    acceptBtn_ = new QPushButton(trText("Accepter"), reqSection);
    acceptBtn_->setObjectName(QStringLiteral("relaiAcceptButton"));
    denyBtn_ = new QPushButton(trText("Refuser"), reqSection);
    denyBtn_->setObjectName(QStringLiteral("relaiDenyButton"));
    reqRow->addWidget(acceptBtn_);
    reqRow->addWidget(denyBtn_);
    reqRow->addStretch(1);
    reqLay->addLayout(reqRow);
    requestsSection_ = reqSection;
    lay->addWidget(reqSection);

    connect(watchBtn_, &QPushButton::clicked, this, [this]() { watchSelected(); });
    connect(leaveBtn_, &QPushButton::clicked, this, [this]() { leaveActiveStream(); });
    connect(streamList_, &QListWidget::itemDoubleClicked, this, [this](QListWidgetItem*) {
        watchSelected();
        const QString id = selectedStreamId();
        if (!id.isEmpty() && state_.value(QLatin1String(qt_contract::kConnected)).toBool())
            enterFullscreen(id);
    });
    connect(streamList_, &QListWidget::currentRowChanged, this, [this](int) {
        if (watchBtn_) {
            watchBtn_->setEnabled(state_.value(QLatin1String(qt_contract::kConnected)).toBool() && streamList_ &&
                                  streamList_->currentItem());
        }
    });
    connect(acceptBtn_, &QPushButton::clicked, this, [this]() {
        const QString id = selectedRequestId();
        if (!id.isEmpty())
            sendCommand(QLatin1String(qt_contract::kCmdAccept), QJsonObject{{QLatin1String(qt_contract::kId), id}});
    });
    connect(denyBtn_, &QPushButton::clicked, this, [this]() {
        const QString id = selectedRequestId();
        if (!id.isEmpty())
            sendCommand(QLatin1String(qt_contract::kCmdDeny), QJsonObject{{QLatin1String(qt_contract::kId), id}});
    });
    connect(reqList_, &QListWidget::itemDoubleClicked, this, [this](QListWidgetItem*) {
        if (acceptBtn_ && acceptBtn_->isEnabled())
            acceptBtn_->click();
    });
    scroll->setWidget(page);
    return scroll;
}

QWidget* StreamPageUi::buildPlayerPage(StreamTab& tab, QWidget* parent) {
    auto* scroll = new ScrollPage(parent);
    scroll->setObjectName(QStringLiteral("relaiStreamContent"));
    scroll->setAttribute(Qt::WA_StyledBackground, true);
    auto* page = new QWidget;
    page->setObjectName("relaiPlayerPage");
    auto* lay = new QVBoxLayout(page);
    lay->setContentsMargins(14, 12, 14, 12);
    lay->setSpacing(0);

    tab.video = new VideoWidget(page, theme_);
    const QString tabId = tab.id;
    tab.video->setContextMenuHandler(
        [this, tabId](const QPoint& globalPos) { openViewerContextMenu(tabId, globalPos); });
    tab.video->setDoubleClickHandler([this, tabId]() {
        if (state_.value(QLatin1String(qt_contract::kViewingId)).toString() != tabId)
            return;
        if (fullscreen_.isActive() && fullscreen_.tabId() == tabId)
            fullscreen_.exit();
        else
            enterFullscreen(tabId);
    });
    lay->addWidget(tab.video, 1);
    scroll->setWidget(page);
    return scroll;
}

void StreamPageUi::sendCommand(const QString& cmd, const QJsonObject& payload) {
    qtCommand(cmd, payload);
}

QString StreamPageUi::selectedStreamId() const {
    if (!streamList_ || !streamList_->currentItem())
        return QString();
    return streamList_->currentItem()->data(Qt::UserRole).toString();
}

QString StreamPageUi::selectedStreamLabel() const {
    if (!streamList_ || !streamList_->currentItem())
        return QString();
    return streamList_->currentItem()->text();
}

QString StreamPageUi::selectedRequestId() const {
    if (!reqList_ || !reqList_->currentItem())
        return QString();
    return reqList_->currentItem()->data(Qt::UserRole).toString();
}

QString StreamPageUi::titleForStream(const QJsonObject& state, const QString& id) const {
    for (const QJsonValue& v : state.value(QLatin1String(qt_contract::kStreams)).toArray()) {
        const QJsonObject o = v.toObject();
        if (o.value(QLatin1String(qt_contract::kId)).toString() != id)
            continue;
        QString name = o.value(QLatin1String(qt_contract::kName)).toString();
        if (name.isEmpty())
            name = o.value(QLatin1String(qt_contract::kLabel)).toString();
        if (name.size() > 40)
            name = name.left(40);
        const QString streamer = o.value(QLatin1String(qt_contract::kStreamer)).toString();
        if (!streamer.isEmpty())
            return streamer + trText(": ") + name;
        return name;
    }
    return QString();
}

QString StreamPageUi::labelForStream(const QJsonObject& state, const QString& id) const {
    for (const QJsonValue& v : state.value(QLatin1String(qt_contract::kStreams)).toArray()) {
        const QJsonObject o = v.toObject();
        if (o.value(QLatin1String(qt_contract::kId)).toString() == id)
            return o.value(QLatin1String(qt_contract::kLabel)).toString();
    }
    return QString();
}

bool StreamPageUi::myStreamTabVisible() const {
    return tabs_ && myStreamPage_ && tabs_->count() > 1 && tabs_->tabText(1) == trText("Paramètres de mon stream");
}

int StreamPageUi::streamTabOffset() const {
    return myStreamTabVisible() ? 2 : 1;
}

int StreamPageUi::streamTabIndexForId(const QString& id) const {
    for (int i = 0; i < streamTabs_.size(); ++i) {
        if (streamTabs_.at(i).id == id)
            return i;
    }
    return -1;
}

QString StreamPageUi::idAtTab(int tabIdx) const {
    if (tabIdx <= 0)
        return QString();
    const int si = tabIdx - streamTabOffset();
    if (si < 0 || si >= streamTabs_.size())
        return QString();
    return streamTabs_.at(si).id;
}

int StreamPageUi::tabIndexForId(const QString& id) const {
    const int si = streamTabIndexForId(id);
    return si >= 0 ? si + streamTabOffset() : -1;
}

StreamPageUi::StreamTab* StreamPageUi::findStreamTab(const QString& id) {
    const int idx = streamTabIndexForId(id);
    return idx >= 0 ? &streamTabs_[idx] : nullptr;
}

void StreamPageUi::ensureStreamTab(const QString& id, const QString& label, bool select, bool sendWatch) {
    if (id.isEmpty())
        return;
    int idx = tabIndexForId(id);
    if (idx < 0) {
        StreamTab tab;
        tab.id = id;
        tab.title = label.isEmpty() ? id : label;
        tab.page = buildPlayerPage(tab, stack_);
        if (tab.video)
            tab.video->setPlaceholder(tab.title, trText("Sélectionne cet onglet pour regarder."));
        stack_->addWidget(tab.page);
        updatingTabs_ = true;
        idx = tabs_->addTab(makeTabIcon(QStringLiteral("stream"), theme_), tab.title);
        tabs_->setTabToolTip(idx, tab.title.toHtmlEscaped());
        updatingTabs_ = false;
        streamTabs_.append(tab);
    } else if (!label.isEmpty()) {
        const int si = streamTabIndexForId(id);
        if (si >= 0 && streamTabs_[si].title != label) {
            streamTabs_[si].title = label;
            const QSignalBlocker blocker(tabs_);
            tabs_->setTabText(idx, label);
            tabs_->setTabToolTip(idx, label.toHtmlEscaped());
        }
    }
    const int si = streamTabIndexForId(id);
    if (select && si >= 0) {
        const int tabIdx = tabIndexForId(id);
        updatingTabs_ = true;
        if (tabIdx >= 0)
            tabs_->setCurrentIndex(tabIdx);
        if (streamTabs_[si].page)
            stack_->setCurrentWidget(streamTabs_[si].page);
        updatingTabs_ = false;
    }
    if (sendWatch && state_.value(QLatin1String(qt_contract::kConnected)).toBool() &&
        id != state_.value(QLatin1String(qt_contract::kViewingId)).toString()) {
        sendCommand(QLatin1String(qt_contract::kCmdWatch), QJsonObject{{QLatin1String(qt_contract::kId), id}});
    }
}

void StreamPageUi::closeStreamTab(int index, bool sendLeave) {
    if (!tabs_ || index <= 0 || index >= tabs_->count())
        return;
    const QString id = idAtTab(index);
    if (id.isEmpty())
        return;
    if (viewerMenu_ && viewerMenuTabId_ == id) {
        viewerMenu_->close();
        viewerMenu_.clear();
        viewerMenuTabId_.clear();
    }
    if (fullscreen_.isActive() && fullscreen_.tabId() == id)
        fullscreen_.exit();
    const int si = streamTabIndexForId(id);
    const bool active = id == state_.value(QLatin1String(qt_contract::kViewingId)).toString();
    if (sendLeave && active)
        sendCommand(QLatin1String(qt_contract::kCmdLeave));
    updatingTabs_ = true;
    if (tabs_->currentIndex() == index) {
        tabs_->setCurrentIndex(0);
        if (stack_ && listPage_)
            stack_->setCurrentWidget(listPage_);
    }
    tabs_->removeTab(index);
    if (si >= 0) {
        if (streamTabs_[si].page) {
            stack_->removeWidget(streamTabs_[si].page);
            streamTabs_[si].page->deleteLater();
        }
        streamTabs_.removeAt(si);
    }
    updatingTabs_ = false;
}

void StreamPageUi::closeStreamTabById(const QString& id) {
    const int idx = tabIndexForId(id);
    if (idx > 0)
        closeStreamTab(idx, false);
}

void StreamPageUi::leaveActiveStream() {
    const QString vid = state_.value(QLatin1String(qt_contract::kViewingId)).toString();
    if (vid.isEmpty())
        return;
    sendCommand(QLatin1String(qt_contract::kCmdLeave));
    const int idx = tabIndexForId(vid);
    if (idx > 0)
        closeStreamTab(idx, false);
}

void StreamPageUi::watchSelected() {
    if (!state_.value(QLatin1String(qt_contract::kConnected)).toBool())
        return;
    const QString id = selectedStreamId();
    if (id.isEmpty())
        return;
    QString title = titleForStream(state_, id);
    if (title.isEmpty())
        title = selectedStreamLabel();
    ensureStreamTab(id, title, true, true);
}

void StreamPageUi::rebuildStreams(const QJsonObject& state, const QString& keepId) {
    if (!streamList_)
        return;
    const QSignalBlocker blocker(streamList_);
    streamList_->clear();
    const QJsonArray arr = state.value(QLatin1String(qt_contract::kStreams)).toArray();
    int select = -1;
    for (int i = 0; i < arr.size(); ++i) {
        const QJsonObject o = arr.at(i).toObject();
        const QString id = o.value(QLatin1String(qt_contract::kId)).toString();
        QString title = titleForStream(state, id);
        if (title.isEmpty())
            title = o.value(QLatin1String(qt_contract::kLabel)).toString();
        auto* item = new QListWidgetItem(title, streamList_);
        item->setData(Qt::UserRole, id);
        if (id == keepId)
            select = i;
    }
    if (select < 0 && streamList_->count() > 0)
        select = 0;
    if (select >= 0)
        streamList_->setCurrentRow(select);
}

void StreamPageUi::rebuildRequests(const QJsonObject& state, const QString& keepId) {
    if (!reqList_)
        return;
    const QSignalBlocker blocker(reqList_);
    reqList_->clear();
    const QJsonArray arr = state.value(QLatin1String(qt_contract::kRequests)).toArray();
    int select = -1;
    for (int i = 0; i < arr.size(); ++i) {
        const QJsonObject o = arr.at(i).toObject();
        const QString id = o.value(QLatin1String(qt_contract::kId)).toString();
        auto* item =
            new QListWidgetItem(i18n::requestLabel(o.value(QLatin1String(qt_contract::kLabel)).toString()), reqList_);
        item->setData(Qt::UserRole, id);
        if (id == keepId)
            select = i;
    }
    if (select < 0 && reqList_->count() > 0)
        select = 0;
    if (select >= 0)
        reqList_->setCurrentRow(select);
}

void StreamPageUi::syncPlayerControls(const QJsonObject& state) {
    const bool muted = state.value(QLatin1String(qt_contract::kAudioMuted)).toBool();
    const bool connected = state.value(QLatin1String(qt_contract::kConnected)).toBool();
    const QString viewingId = state.value(QLatin1String(qt_contract::kViewingId)).toString();
    const int volume = qBound(0, state.value(QLatin1String(qt_contract::kVolume)).toInt(100), 100);
    updating_ = true;
    if (viewerMenu_) {
        if (!connected || viewingId != viewerMenuTabId_ || viewerMenuTabId_.isEmpty()) {
            viewerMenu_->close();
            viewerMenu_.clear();
            viewerMenuTabId_.clear();
        } else {
            auto* menu = static_cast<ViewerContextMenu*>(viewerMenu_.data());
            menu->setVolume(volume);
            menu->setMuted(muted);
        }
    }
    updating_ = false;
}

void StreamPageUi::openVideoInfoWindow() {
    if (videoInfoWindow_) {
        videoInfoWindow_->refresh();
        videoInfoWindow_->show();
        videoInfoWindow_->raise();
        videoInfoWindow_->activateWindow();
        return;
    }
    auto* win = new VideoInfoWindow(page_ ? page_->window() : nullptr, theme_);
    win->setProvider([]() {
        const QString resp = qtCommand(QLatin1String(qt_contract::kCmdVideoInfo));
        return QJsonDocument::fromJson(resp.toUtf8()).object();
    });
    videoInfoWindow_ = win;
    win->show();
    win->raise();
    win->activateWindow();
}

void StreamPageUi::openViewerContextMenu(const QString& tabId, const QPoint& globalPos) {
    if (!state_.value(QLatin1String(qt_contract::kConnected)).toBool())
        return;
    if (state_.value(QLatin1String(qt_contract::kViewingId)).toString() != tabId)
        return;
    StreamTab* tab = findStreamTab(tabId);
    if (!tab || !tab->video)
        return;
    if (viewerMenu_) {
        viewerMenu_->close();
        viewerMenu_.clear();
        viewerMenuTabId_.clear();
    }
    auto* menu = new ViewerContextMenu(tab->video);
    viewerMenu_ = menu;
    viewerMenuTabId_ = tabId;
    menu->setVolume(state_.value(QLatin1String(qt_contract::kVolume)).toInt(100));
    menu->setMuted(state_.value(QLatin1String(qt_contract::kAudioMuted)).toBool());
    menu->setOnStop([this, tabId]() {
        sendCommand(QLatin1String(qt_contract::kCmdLeave));
        closeStreamTabById(tabId);
    });
    menu->setOnVolume([this](int value) {
        if (!volumeTimer_)
            return;
        pendingVolume_ = value;
        volumeTimer_->start();
    });
    menu->setOnMuted([this](bool muted) {
        sendCommand(QLatin1String(qt_contract::kCmdSetSound), QJsonObject{{QLatin1String(qt_contract::kOn), !muted}});
    });
    menu->setOnFullscreen([this, tabId]() { enterFullscreen(tabId); });
    menu->setOnVideoInfo([this]() { openVideoInfoWindow(); });
    connect(menu, &QObject::destroyed, this, [this](QObject* obj) {
        if (viewerMenu_.data() == obj) {
            viewerMenu_.clear();
            viewerMenuTabId_.clear();
        }
    });
    menu->showAt(globalPos);
}

void StreamPageUi::applyState(const QJsonObject& state) {
    state_ = state;
    const bool connected = state.value(QLatin1String(qt_contract::kConnected)).toBool();
    const bool viewing = !state.value(QLatin1String(qt_contract::kViewingId)).toString().isEmpty();
    const bool publishActive = state.value(QLatin1String(qt_contract::kPublishActive)).toBool();
    const bool publishPaused = state.value(QLatin1String(qt_contract::kPublishPaused)).toBool();

    syncMyStreamTab(publishActive);
    if (publishActive)
        applyMyStreamState(state);

    const QJsonArray streams = state.value(QLatin1String(qt_contract::kStreams)).toArray();
    streamsCountLabel_->setText(QString::number(streams.size()));
    const QString keepStream = selectedStreamId();
    rebuildStreams(state, keepStream);

    // Ferme automatiquement les onglets des flux termines.
    QSet<QString> activeStreams;
    for (const QJsonValue& v : streams)
        activeStreams.insert(v.toObject().value(QLatin1String(qt_contract::kId)).toString());
    QStringList ended;
    for (const StreamTab& t : streamTabs_) {
        if (!activeStreams.contains(t.id))
            ended.append(t.id);
    }
    for (const QString& id : ended) {
        const int idx = tabIndexForId(id);
        if (idx > 0)
            closeStreamTab(idx, false);
    }

    const QJsonArray requests = state.value(QLatin1String(qt_contract::kRequests)).toArray();
    requestsCountLabel_->setText(QString::number(requests.size()));
    requestsSection_->setVisible(!requests.isEmpty());
    const QString keepReq = selectedRequestId();
    rebuildRequests(state, keepReq);

    watchBtn_->setEnabled(connected && streamList_->currentItem() != nullptr);
    leaveBtn_->setEnabled(viewing);
    shareBtn_->setVisible(!publishActive);
    shareBtn_->setEnabled(connected && !publishActive);
    pauseBtn_->setVisible(publishActive);
    pauseBtn_->setEnabled(publishActive);
    pauseBtn_->setText(publishPaused ? trText("Reprendre le stream") : trText("Mettre le stream en pause"));
    stopBtn_->setVisible(publishActive);
    stopBtn_->setEnabled(publishActive);

    const QString pubStatus = publishActive
                                  ? i18n::statusText(state.value(QLatin1String(qt_contract::kPublishStatus)).toString())
                                  : QString();
    publishStatusLabel_->setText(pubStatus);
    publishStatusLabel_->setStyleSheet(
        publishActive ? QStringLiteral("color: %1; font-weight: 600;").arg(theme_.accent.name()) : QString());
    publishStatusLabel_->setVisible(!pubStatus.isEmpty());

    acceptBtn_->setEnabled(reqList_->currentItem() != nullptr);
    denyBtn_->setEnabled(reqList_->currentItem() != nullptr);

    // Ouvre automatiquement un onglet si le flux regarde change (hot reload,
    // visionnage lance hors UI, changement de flux).
    const QString viewingId = state.value(QLatin1String(qt_contract::kViewingId)).toString();
    if (viewingId != lastViewingId_) {
        if (!viewingId.isEmpty()) {
            QString title = titleForStream(state, viewingId);
            if (title.isEmpty())
                title = labelForStream(state, viewingId);
            if (title.isEmpty())
                title = state.value(QLatin1String(qt_contract::kViewName)).toString();
            if (title.isEmpty())
                title = trText("Flux");
            ensureStreamTab(viewingId, title, true, false);
        }
        lastViewingId_ = viewingId;
    }
    if (fullscreen_.isActive() && (!connected || viewingId != fullscreen_.tabId()))
        fullscreen_.exit();

    // Met a jour les titres d'onglets avec les libelles courants.
    for (StreamTab& t : streamTabs_) {
        const QString title = titleForStream(state, t.id);
        if (!title.isEmpty() && title != t.title) {
            t.title = title;
            const int tabIdx = tabIndexForId(t.id);
            if (tabIdx > 0) {
                const QSignalBlocker blocker(tabs_);
                tabs_->setTabText(tabIdx, title);
                tabs_->setTabToolTip(tabIdx, title.toHtmlEscaped());
            }
        }
    }

    syncPlayerControls(state);

    // Placeholders/etat des players.
    for (StreamTab& t : streamTabs_) {
        if (!t.video)
            continue;
        const bool active = viewingId == t.id;
        if (active) {
            const QString rawStatus = state.value(QLatin1String(qt_contract::kViewStatus)).toString();
            const QString status = i18n::statusText(rawStatus);
            t.video->setPlaceholder(state.value(QLatin1String(qt_contract::kViewName)).toString(), status);
            const bool isError =
                rawStatus.startsWith(QStringLiteral("Erreur : ")) || rawStatus.startsWith(QStringLiteral("Echec : "));
            t.video->setErrorMessage(isError ? status : QString());
        } else {
            t.video->clearFrame();
            t.video->setErrorMessage(QString());
            const QString sub = connected ? trText("Sélectionne cet onglet pour regarder.") : trText("Hors ligne");
            t.video->setPlaceholder(t.title, sub);
        }
    }
}

void StreamPageUi::setFrame(const QImage& image) {
    const QString viewingId = state_.value(QLatin1String(qt_contract::kViewingId)).toString();
    if (viewingId.isEmpty())
        return;
    if (StreamTab* tab = findStreamTab(viewingId)) {
        if (tab->video)
            tab->video->setFrame(image);
    }
}

void StreamPageUi::enterFullscreen(const QString& tabId) {
    QWidget* host = page_ ? page_->window() : nullptr;
    if (!host)
        return;
    StreamTab* tab = findStreamTab(tabId);
    if (!tab || !tab->video || !tab->page) {
        if (fullscreen_.isActive() && fullscreen_.tabId() != tabId)
            fullscreen_.exit();
        return;
    }
    QWidget* playerContent = tab->video->parentWidget();
    fullscreen_.enter(host, tabId, playerContent ? playerContent : tab->page.data(), tab->video, theme_);
}

void StreamPageUi::openShareDialog() {
    if (!runShareFlow(page_ ? page_->window() : nullptr, state_))
        return;
    publishStatusLabel_->setText(trText("Démarrage du partage..."));
    publishStatusLabel_->setStyleSheet(QStringLiteral("color: %1;").arg(theme_.muted.name()));
}

void StreamPageUi::openOptionsDialog() {
    runOptionsFlow(page_ ? page_->window() : nullptr, state_);
}

StreamPageUi* createStreamPage(QWidget* parent, const Theme& theme) {
    return new StreamPageUi(parent, theme);
}

void updateStreamPage(StreamPageUi* page, const QJsonObject& state) {
    if (page)
        page->applyState(state);
}

void setStreamPageFrame(StreamPageUi* page, const QImage& image) {
    if (page)
        page->setFrame(image);
}
