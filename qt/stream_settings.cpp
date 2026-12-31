#include "stream_page.h"
#include "qt_contract_generated.h"
#include "i18n.h"

#include <QCheckBox>
#include <QComboBox>
#include <QGridLayout>
#include <QHBoxLayout>
#include <QJsonArray>
#include <QLabel>
#include <QLineEdit>
#include <QListWidget>
#include <QPushButton>
#include <QSignalBlocker>
#include <QSpinBox>
#include <QStackedWidget>
#include <QTabWidget>
#include <QVBoxLayout>

#include "qt_shared.h"
#include "stream_options.h"

QWidget* StreamPageUi::buildMyStreamPage(QWidget* parent) {
    auto* page = new ScrollPage(parent);
    page->setObjectName(QStringLiteral("relaiMyStreamPage"));
    page->setAttribute(Qt::WA_StyledBackground, true);
    auto* content = new QWidget;
    content->setObjectName(QStringLiteral("relaiMyStreamContent"));
    auto* lay = new QVBoxLayout(content);
    lay->setContentsMargins(16, 14, 16, 16);
    lay->setSpacing(10);

    auto* title = new QLabel(trText("Paramètres de mon stream"), content);
    title->setObjectName(QStringLiteral("relaiStreamSection"));
    lay->addWidget(title);
    myStreamStatusLabel_ = new QLabel(content);
    myStreamStatusLabel_->setObjectName(QStringLiteral("relaiStreamMuted"));
    myStreamStatusLabel_->setTextFormat(Qt::PlainText);
    lay->addWidget(myStreamStatusLabel_);

    auto* tabs = new QTabWidget(content);
    tabs->setObjectName(QStringLiteral("relaiMyStreamTabs"));
    myStreamTabs_ = tabs;
    auto* settingsScroll = new ScrollPage(tabs);
    settingsScroll->setObjectName(QStringLiteral("relaiMyStreamSettingsScroll"));
    auto* settingsPage = new QWidget;
    settingsPage->setObjectName(QStringLiteral("relaiMyStreamSettingsPage"));
    auto* settingsLay = new QVBoxLayout(settingsPage);
    settingsLay->setContentsMargins(12, 12, 12, 12);
    settingsLay->setSpacing(10);

    auto* grid = new QGridLayout();
    grid->setContentsMargins(0, 0, 0, 0);
    grid->setHorizontalSpacing(12);
    grid->setVerticalSpacing(8);
    grid->setColumnStretch(1, 1);

    auto addRow = [&](int row, const QString& text, QWidget* field) {
        auto* label = new QLabel(text, settingsPage);
        label->setObjectName(QStringLiteral("relaiStreamMuted"));
        grid->addWidget(label, row, 0);
        grid->addWidget(field, row, 1);
    };

    myStreamNameEdit_ = new QLineEdit(settingsPage);
    myStreamNameEdit_->setObjectName(QStringLiteral("relaiMyStreamName"));
    myStreamNameEdit_->setMaxLength(kStreamNameMaxLength);
    myStreamNameEdit_->setPlaceholderText(trText("Nom du stream"));
    addRow(0, trText("Nom du stream"), myStreamNameEdit_);

    myStreamAccessibility_ = new QComboBox(settingsPage);
    myStreamAccessibility_->setObjectName(QStringLiteral("relaiMyStreamAccessibility"));
    for (const StreamIntOption& opt : kStreamAccessibilityOptions)
        myStreamAccessibility_->addItem(trText(opt.label), opt.value);
    addRow(1, trText("Confidentialité"), myStreamAccessibility_);

    myStreamViewerLimit_ = new QSpinBox(settingsPage);
    myStreamViewerLimit_->setObjectName(QStringLiteral("relaiMyStreamViewerLimit"));
    myStreamViewerLimit_->setRange(0, kStreamViewerLimitMax);
    myStreamViewerLimit_->setSpecialValueText(trText("Illimité"));
    addRow(2, trText("Limite de spectateurs"), myStreamViewerLimit_);

    myStreamBitrate_ = new QSpinBox(settingsPage);
    myStreamBitrate_->setObjectName(QStringLiteral("relaiMyStreamBitrate"));
    myStreamBitrate_->setRange(kStreamBitrateMinKbps, kStreamBitrateMaxKbps);
    myStreamBitrate_->setSingleStep(kStreamBitrateStepKbps);
    myStreamBitrate_->setSuffix(trText(" kbps"));
    addRow(3, trText("Débit vidéo"), myStreamBitrate_);

    myStreamFps_ = new QComboBox(settingsPage);
    myStreamFps_->setObjectName(QStringLiteral("relaiMyStreamFps"));
    for (const StreamIntOption& opt : kStreamFpsOptions)
        myStreamFps_->addItem(QString::fromLatin1(opt.label), opt.value);
    addRow(4, trText("Images par seconde"), myStreamFps_);

    myStreamResolution_ = new QComboBox(settingsPage);
    myStreamResolution_->setObjectName(QStringLiteral("relaiMyStreamResolution"));
    for (const StreamTextOption& opt : kStreamResolutionOptions)
        myStreamResolution_->addItem(trText(opt.label), QString::fromLatin1(opt.value));
    addRow(5, trText("Résolution"), myStreamResolution_);

    myStreamDebugChk_ = new QCheckBox(trText("Logging"), settingsPage);
    myStreamDebugChk_->setObjectName(QStringLiteral("relaiMyStreamDebug"));
    myStreamDebugChk_->setToolTip(trText("Désactivé : journalise seulement les lignes INFO et ERREUR. Activé : ajoute "
                                         "les WARN, DEBUG et toutes les lignes rx/tx."));
    addRow(6, trText("Diagnostic"), myStreamDebugChk_);

    auto* metaRow = new QHBoxLayout();
    myStreamCodecLabel_ = new QLabel(settingsPage);
    myStreamCodecLabel_->setObjectName(QStringLiteral("relaiStreamMuted"));
    myStreamAudioLabel_ = new QLabel(settingsPage);
    myStreamAudioLabel_->setObjectName(QStringLiteral("relaiStreamMuted"));
    metaRow->addWidget(myStreamCodecLabel_);
    metaRow->addSpacing(18);
    metaRow->addWidget(myStreamAudioLabel_);
    metaRow->addStretch(1);
    settingsLay->addLayout(grid);
    settingsLay->addLayout(metaRow);

    auto* viewersTitle = new QLabel(trText("Spectateurs connectés"), settingsPage);
    viewersTitle->setObjectName(QStringLiteral("relaiStreamSection"));
    settingsLay->addWidget(viewersTitle);
    myStreamViewers_ = new QListWidget(settingsPage);
    myStreamViewers_->setObjectName(QStringLiteral("relaiMyStreamViewers"));
    myStreamViewers_->setSelectionMode(QAbstractItemView::NoSelection);
    myStreamViewers_->setMaximumHeight(90);
    myStreamViewers_->setAlternatingRowColors(false);
    settingsLay->addWidget(myStreamViewers_);

    auto* waitingTitle = new QLabel(trText("Liste d'attente"), settingsPage);
    waitingTitle->setObjectName(QStringLiteral("relaiStreamSection"));
    settingsLay->addWidget(waitingTitle);
    myStreamWaiting_ = new QListWidget(settingsPage);
    myStreamWaiting_->setObjectName(QStringLiteral("relaiMyStreamWaiting"));
    myStreamWaiting_->setSelectionMode(QAbstractItemView::SingleSelection);
    myStreamWaiting_->setMinimumHeight(54);
    myStreamWaiting_->setMaximumHeight(140);
    myStreamWaiting_->setAlternatingRowColors(false);
    settingsLay->addWidget(myStreamWaiting_);
    auto* reqRow = new QHBoxLayout();
    reqRow->setSpacing(8);
    myStreamAcceptBtn_ = new QPushButton(trText("Accepter"), settingsPage);
    myStreamAcceptBtn_->setObjectName(QStringLiteral("relaiMyStreamAccept"));
    myStreamDenyBtn_ = new QPushButton(trText("Refuser"), settingsPage);
    myStreamDenyBtn_->setObjectName(QStringLiteral("relaiMyStreamDeny"));
    reqRow->addWidget(myStreamAcceptBtn_);
    reqRow->addWidget(myStreamDenyBtn_);
    reqRow->addStretch(1);
    settingsLay->addLayout(reqRow);
    settingsLay->addStretch(1);
    settingsScroll->setWidget(settingsPage);

    tabs->addTab(settingsScroll, trText("Réglages"));
    myStreamStatsPage_ = new StreamStatsPage(theme_, tabs);
    tabs->addTab(myStreamStatsPage_, trText("Statistiques"));
    tabs->addTab(buildMyStreamDebugTab(tabs), trText("Logs"));
    connect(tabs, &QTabWidget::currentChanged, this, [this](int idx) {
        if (idx == 1 && myStreamStatsPage_)
            myStreamStatsPage_->refresh();
        if (idx == 2)
            refreshMyStreamDebugLog();
    });
    lay->addWidget(tabs, 1);
    page->setWidget(content);

    auto schedule = [this]() {
        if (!updatingMyStream_ && myStreamApplyTimer_)
            myStreamApplyTimer_->start();
    };
    connect(myStreamNameEdit_, &QLineEdit::editingFinished, this, [this]() {
        if (!updatingMyStream_)
            applyMyStreamSettings();
    });
    connect(myStreamAccessibility_, QOverload<int>::of(&QComboBox::currentIndexChanged), this,
            [schedule](int) { schedule(); });
    connect(myStreamViewerLimit_, QOverload<int>::of(&QSpinBox::valueChanged), this, [schedule](int) { schedule(); });
    connect(myStreamBitrate_, QOverload<int>::of(&QSpinBox::valueChanged), this, [schedule](int) { schedule(); });
    connect(myStreamFps_, QOverload<int>::of(&QComboBox::currentIndexChanged), this, [schedule](int) { schedule(); });
    connect(myStreamResolution_, QOverload<int>::of(&QComboBox::currentIndexChanged), this,
            [schedule](int) { schedule(); });
    connect(myStreamDebugChk_, &QCheckBox::toggled, this, [schedule](bool) { schedule(); });
    connect(myStreamWaiting_, &QListWidget::currentRowChanged, this, [this](int) {
        const bool has = myStreamWaiting_ && myStreamWaiting_->currentItem() != nullptr;
        if (myStreamAcceptBtn_)
            myStreamAcceptBtn_->setEnabled(has);
        if (myStreamDenyBtn_)
            myStreamDenyBtn_->setEnabled(has);
    });
    connect(myStreamAcceptBtn_, &QPushButton::clicked, this, [this]() {
        const QString id = myStreamWaiting_ && myStreamWaiting_->currentItem()
                               ? myStreamWaiting_->currentItem()->data(Qt::UserRole).toString()
                               : QString();
        if (!id.isEmpty())
            sendCommand(QLatin1String(qt_contract::kCmdAccept), QJsonObject{{QLatin1String(qt_contract::kId), id}});
    });
    connect(myStreamDenyBtn_, &QPushButton::clicked, this, [this]() {
        const QString id = myStreamWaiting_ && myStreamWaiting_->currentItem()
                               ? myStreamWaiting_->currentItem()->data(Qt::UserRole).toString()
                               : QString();
        if (!id.isEmpty())
            sendCommand(QLatin1String(qt_contract::kCmdDeny), QJsonObject{{QLatin1String(qt_contract::kId), id}});
    });
    connect(myStreamWaiting_, &QListWidget::itemDoubleClicked, this, [this](QListWidgetItem*) {
        if (myStreamAcceptBtn_ && myStreamAcceptBtn_->isEnabled())
            myStreamAcceptBtn_->click();
    });
    myStreamAcceptBtn_->setEnabled(false);
    myStreamDenyBtn_->setEnabled(false);
    return page;
}

void StreamPageUi::syncMyStreamTab(bool publishActive) {
    if (!tabs_ || !stack_)
        return;
    if (publishActive) {
        if (!myStreamPage_) {
            myStreamPage_ = buildMyStreamPage(stack_);
            stack_->addWidget(myStreamPage_);
        }
        startMyStreamDebugLog();
        if (myStreamStatsPage_)
            myStreamStatsPage_->setActive(true);
        if (!myStreamTabVisible()) {
            updatingTabs_ = true;
            const int idx =
                tabs_->insertTab(1, makeTabIcon(QStringLiteral("info"), theme_), trText("Paramètres de mon stream"));
            tabs_->setTabToolTip(idx, trText("Paramètres de mon stream"));
            tabs_->setTabButton(idx, QTabBar::RightSide, nullptr);
            tabs_->setCurrentIndex(idx);
            if (stack_)
                stack_->setCurrentWidget(myStreamPage_);
            if (myStreamPage_)
                myStreamPage_->setFocus(Qt::OtherFocusReason);
            updatingTabs_ = false;
        }
    } else {
        stopMyStreamDebugLog();
        if (myStreamStatsPage_)
            myStreamStatsPage_->setActive(false);
        if (myStreamApplyTimer_)
            myStreamApplyTimer_->stop();
        if (myStreamTabVisible()) {
            updatingTabs_ = true;
            if (tabs_->currentIndex() == 1) {
                tabs_->setCurrentIndex(0);
                if (listPage_)
                    stack_->setCurrentWidget(listPage_);
            }
            tabs_->removeTab(1);
            updatingTabs_ = false;
        }
    }
}

void StreamPageUi::applyMyStreamState(const QJsonObject& state) {
    if (!myStreamPage_)
        return;
    updatingMyStream_ = true;
    const QString name = state.value(QLatin1String(qt_contract::kPublishName)).toString();
    if (myStreamNameEdit_ && !myStreamNameEdit_->hasFocus() && myStreamNameEdit_->text() != name) {
        myStreamNameEdit_->setText(name);
    }
    if (myStreamAccessibility_) {
        const int acc =
            qBound(kStreamAccessibilityMin,
                   state.value(QLatin1String(qt_contract::kPublishAccessibility)).toInt(kStreamAccessibilityMin),
                   kStreamAccessibilityMax);
        const int idx = myStreamAccessibility_->findData(acc);
        myStreamAccessibility_->setCurrentIndex(idx >= 0 ? idx : 0);
    }
    if (myStreamViewerLimit_) {
        myStreamViewerLimit_->setValue(qMax(0, state.value(QLatin1String(qt_contract::kPublishViewerLimit)).toInt()));
    }
    if (myStreamBitrate_) {
        int kbps = streamBitrateBpsToKbps(state.value(QLatin1String(qt_contract::kPublishBitrate)).toInt());
        if (kbps <= 0)
            kbps = kStreamDefaultBitrateKbps;
        myStreamBitrate_->setValue(qBound(kStreamBitrateMinKbps, kbps, kStreamBitrateMaxKbps));
    }
    if (myStreamFps_) {
        const QString codec = state.value(QLatin1String(qt_contract::kPublishCodec)).toString();
        const int fps = state.value(QLatin1String(qt_contract::kPublishFps)).toInt(kStreamDefaultFps);
        streamPopulateFpsCombo(myStreamFps_, codec, fps > 0 ? fps : kStreamDefaultFps);
    }
    if (myStreamResolution_) {
        QString res = state.value(QLatin1String(qt_contract::kPublishResolution)).toString();
        if (res.isEmpty())
            res = QString::fromLatin1(kStreamResolutionSource);
        int idx = myStreamResolution_->findData(res);
        if (idx < 0)
            idx = myStreamResolution_->findData(QString::fromLatin1(kStreamResolutionSource));
        myStreamResolution_->setCurrentIndex(idx >= 0 ? idx : 0);
    }
    if (myStreamDebugChk_) {
        myStreamDebugChk_->setChecked(state.value(QLatin1String(qt_contract::kPublishDebug)).toBool(false));
    }
    if (myStreamStatusLabel_) {
        QString status = i18n::statusText(state.value(QLatin1String(qt_contract::kPublishStatus)).toString());
        if (status.isEmpty())
            status = state.value(QLatin1String(qt_contract::kPublishPaused)).toBool() ? trText("En pause")
                                                                                      : trText("En direct");
        myStreamStatusLabel_->setText(status);
    }
    if (myStreamCodecLabel_) {
        QString codec = state.value(QLatin1String(qt_contract::kPublishCodec)).toString().toUpper();
        if (codec.isEmpty())
            codec = QStringLiteral("-");
        if (state.value(QLatin1String(qt_contract::kPublishHardware)).toBool())
            codec += trText(" (GPU)");
        myStreamCodecLabel_->setText(trText("Codec : ") + codec);
    }
    if (myStreamAudioLabel_) {
        myStreamAudioLabel_->setText(
            trText("Audio : ") +
            (state.value(QLatin1String(qt_contract::kPublishAudio)).toBool() ? trText("activé") : trText("désactivé")));
    }
    if (myStreamViewers_) {
        const QSignalBlocker blocker(myStreamViewers_);
        myStreamViewers_->clear();
        for (const QJsonValue& v : state.value(QLatin1String(qt_contract::kPublishViewers)).toArray()) {
            auto* item = new QListWidgetItem(v.toString(), myStreamViewers_);
            item->setFlags(item->flags() & ~Qt::ItemIsSelectable);
        }
    }
    if (myStreamWaiting_) {
        const QSignalBlocker blocker(myStreamWaiting_);
        const QString keep = myStreamWaiting_->currentItem()
                                 ? myStreamWaiting_->currentItem()->data(Qt::UserRole).toString()
                                 : QString();
        myStreamWaiting_->clear();
        int select = -1;
        const QJsonArray arr = state.value(QLatin1String(qt_contract::kRequests)).toArray();
        for (int i = 0; i < arr.size(); ++i) {
            const QJsonObject o = arr.at(i).toObject();
            auto* item = new QListWidgetItem(i18n::requestLabel(o.value(QLatin1String(qt_contract::kLabel)).toString()),
                                             myStreamWaiting_);
            const QString id = o.value(QLatin1String(qt_contract::kId)).toString();
            item->setData(Qt::UserRole, id);
            if (!keep.isEmpty() && id == keep)
                select = i;
        }
        if (select < 0 && myStreamWaiting_->count() > 0)
            select = 0;
        if (select >= 0)
            myStreamWaiting_->setCurrentRow(select);
        const bool has = myStreamWaiting_->currentItem() != nullptr;
        if (myStreamAcceptBtn_)
            myStreamAcceptBtn_->setEnabled(has);
        if (myStreamDenyBtn_)
            myStreamDenyBtn_->setEnabled(has);
    }
    updatingMyStream_ = false;
}

void StreamPageUi::applyMyStreamSettings() {
    if (!myStreamPage_ || updatingMyStream_ || !state_.value(QLatin1String(qt_contract::kPublishActive)).toBool())
        return;
    QJsonObject payload;
    payload[QLatin1String(qt_contract::kName)] =
        myStreamNameEdit_ ? myStreamNameEdit_->text().trimmed()
                          : state_.value(QLatin1String(qt_contract::kPublishName)).toString();
    payload[QLatin1String(qt_contract::kAccessibility)] =
        myStreamAccessibility_ ? myStreamAccessibility_->currentData().toInt()
                               : state_.value(QLatin1String(qt_contract::kPublishAccessibility)).toInt(1);
    payload[QLatin1String(qt_contract::kViewerLimit)] =
        myStreamViewerLimit_ ? myStreamViewerLimit_->value()
                             : state_.value(QLatin1String(qt_contract::kPublishViewerLimit)).toInt();
    payload[QLatin1String(qt_contract::kBitrate)] =
        myStreamBitrate_ ? streamBitrateKbpsToBps(myStreamBitrate_->value())
                         : state_.value(QLatin1String(qt_contract::kPublishBitrate)).toInt();
    payload[QLatin1String(qt_contract::kFps)] =
        myStreamFps_ ? myStreamFps_->currentData().toInt()
                     : state_.value(QLatin1String(qt_contract::kPublishFps)).toInt(kStreamDefaultFps);
    payload[QLatin1String(qt_contract::kResolution)] =
        myStreamResolution_ ? myStreamResolution_->currentData().toString()
                            : state_.value(QLatin1String(qt_contract::kPublishResolution))
                                  .toString(QString::fromLatin1(kStreamResolutionSource));
    payload[QLatin1String(qt_contract::kDebug)] =
        myStreamDebugChk_ ? myStreamDebugChk_->isChecked()
                          : state_.value(QLatin1String(qt_contract::kPublishDebug)).toBool(false);
    state_[QLatin1String(qt_contract::kPublishName)] = payload.value(QLatin1String(qt_contract::kName)).toString();
    state_[QLatin1String(qt_contract::kPublishAccessibility)] =
        payload.value(QLatin1String(qt_contract::kAccessibility)).toInt();
    state_[QLatin1String(qt_contract::kPublishViewerLimit)] =
        payload.value(QLatin1String(qt_contract::kViewerLimit)).toInt();
    state_[QLatin1String(qt_contract::kPublishBitrate)] = payload.value(QLatin1String(qt_contract::kBitrate)).toInt();
    state_[QLatin1String(qt_contract::kPublishFps)] = payload.value(QLatin1String(qt_contract::kFps)).toInt();
    state_[QLatin1String(qt_contract::kPublishResolution)] =
        payload.value(QLatin1String(qt_contract::kResolution)).toString();
    state_[QLatin1String(qt_contract::kPublishDebug)] = payload.value(QLatin1String(qt_contract::kDebug)).toBool(false);
    sendCommand(QLatin1String(qt_contract::kCmdUpdateStream), payload);
}
