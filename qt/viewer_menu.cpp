#include "viewer_menu.h"
#include "i18n.h"

#include <QAction>
#include <QHBoxLayout>
#include <QLabel>
#include <QSignalBlocker>
#include <QSlider>
#include <QVBoxLayout>
#include <QWidget>
#include <QWidgetAction>

ViewerContextMenu::ViewerContextMenu(QWidget* parent) : QMenu(parent) {
    setObjectName(QStringLiteral("relaiViewerContextMenu"));
    setAttribute(Qt::WA_DeleteOnClose, true);

    stopAction_ = addAction(trText("Arrêter de regarder le stream"));
    stopAction_->setObjectName(QStringLiteral("relaiViewerMenuStop"));
    addSeparator();

    fullscreenAction_ = addAction(trText("Plein écran"));
    fullscreenAction_->setObjectName(QStringLiteral("relaiViewerMenuFullscreen"));

    videoInfoAction_ = addAction(trText("Information vidéo"));
    videoInfoAction_->setObjectName(QStringLiteral("relaiViewerMenuVideoInfo"));
    addSeparator();

    // Ligne volume : libelle + pourcentage + slider natif (QWidgetAction pour
    // conserver le glissement du curseur dans le menu). Aucun style propre : palette/QSS TS3.
    auto* volumeAction = new QWidgetAction(this);
    volumeAction->setObjectName(QStringLiteral("relaiViewerMenuVolumeAction"));
    volumeAction->setText(trText("Volume du stream"));
    auto* volumeBox = new QWidget;
    volumeBox->setObjectName(QStringLiteral("relaiViewerMenuVolumeBox"));
    volumeBox->setMinimumWidth(230);
    auto* volLay = new QVBoxLayout(volumeBox);
    volLay->setContentsMargins(10, 4, 10, 6);
    volLay->setSpacing(6);
    auto* head = new QHBoxLayout();
    head->setSpacing(8);
    auto* volumeLabel = new QLabel(trText("Volume du stream"), volumeBox);
    volumeLabel->setObjectName(QStringLiteral("relaiViewerMenuLabel"));
    volumeValue_ = new QLabel(QStringLiteral("100%"), volumeBox);
    volumeValue_->setObjectName(QStringLiteral("relaiViewerMenuValue"));
    head->addWidget(volumeLabel);
    head->addStretch(1);
    head->addWidget(volumeValue_);
    volLay->addLayout(head);
    volumeSlider_ = new QSlider(Qt::Horizontal, volumeBox);
    volumeSlider_->setObjectName(QStringLiteral("relaiViewerMenuVolume"));
    volumeSlider_->setAccessibleName(trText("Volume du stream"));
    volumeSlider_->setRange(0, 100);
    volumeSlider_->setValue(100);
    volumeSlider_->setFixedHeight(22);
    volumeSlider_->setMinimumWidth(200);
    volumeSlider_->setSizePolicy(QSizePolicy::Expanding, QSizePolicy::Fixed);
    volumeLabel->setBuddy(volumeSlider_);
    volLay->addWidget(volumeSlider_);
    volumeAction->setDefaultWidget(volumeBox);
    addAction(volumeAction);
    addSeparator();

    muteAction_ = addAction(trText("Rendre le stream muet"));
    muteAction_->setObjectName(QStringLiteral("relaiViewerMenuMute"));
    muteAction_->setCheckable(true);

    connect(stopAction_, &QAction::triggered, this, [this]() {
        if (onStop_)
            onStop_();
        close();
    });
    connect(fullscreenAction_, &QAction::triggered, this, [this]() {
        if (onFullscreen_)
            onFullscreen_();
        close();
    });
    connect(videoInfoAction_, &QAction::triggered, this, [this]() {
        if (onVideoInfo_)
            onVideoInfo_();
        close();
    });
    connect(volumeSlider_, &QSlider::valueChanged, this, [this](int v) {
        if (volumeValue_)
            volumeValue_->setText(QString::number(v) + "%");
        if (!updating_ && onVolume_)
            onVolume_(v);
    });
    connect(muteAction_, &QAction::triggered, this, [this](bool checked) {
        if (!updating_ && onMuted_)
            onMuted_(checked);
    });
}

void ViewerContextMenu::setVolume(int volume) {
    if (!volumeSlider_ || volumeSlider_->isSliderDown())
        return;
    const int v = qBound(0, volume, 100);
    {
        QSignalBlocker blocker(volumeSlider_);
        volumeSlider_->setValue(v);
    }
    if (volumeValue_)
        volumeValue_->setText(QString::number(v) + "%");
}

void ViewerContextMenu::setMuted(bool muted) {
    if (!muteAction_)
        return;
    const QSignalBlocker blocker(muteAction_);
    muteAction_->setChecked(muted);
}

void ViewerContextMenu::showAt(const QPoint& globalPos) {
    popup(globalPos);
}
