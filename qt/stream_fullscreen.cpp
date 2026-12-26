#include "stream_fullscreen.h"
#include "i18n.h"

#include <QKeySequence>
#include <QLayout>
#include <QPushButton>
#include <QShortcut>
#include <QVBoxLayout>
#include <QWidget>

#include "theme.h"
#include "widgets.h"

FullscreenViewer::FullscreenViewer(QObject* parent) : QObject(parent) {}

FullscreenViewer::~FullscreenViewer() {
    exit(false);
}

bool FullscreenViewer::isActive() const {
    return !overlay_.isNull();
}

QString FullscreenViewer::tabId() const {
    return tabId_;
}

void FullscreenViewer::enter(QWidget* host, const QString& tabId, QWidget* playerPage, VideoWidget* video,
                             const Theme& theme) {
    if (overlay_) {
        if (tabId == tabId_)
            return;
        exit();
    }
    if (!host || !playerPage || !video)
        return;

    auto* overlay = new QWidget(host);
    overlay->setObjectName(QStringLiteral("relaiViewerOverlay"));
    overlay->setAttribute(Qt::WA_StyledBackground, true);
    overlay->setFocusPolicy(Qt::StrongFocus);
    overlay->setStyleSheet(
        QStringLiteral("#relaiViewerOverlay { background: %1; }"
                       "QPushButton#relaiViewerExitFullscreen { background: %2; color: %3; border: 1px solid %4;"
                       " border-radius: 4px; padding: 6px 12px; font-weight: 600; }"
                       "QPushButton#relaiViewerExitFullscreen:hover { border-color: %5; color: %5; }")
            .arg(theme.content.name(), theme.chrome.name(), theme.text.name(), theme.border.name(),
                 theme.accent.name()));

    auto* exitBtn = new QPushButton(trText("Quitter le plein écran"), overlay);
    exitBtn->setObjectName(QStringLiteral("relaiViewerExitFullscreen"));
    exitBtn->setCursor(Qt::PointingHandCursor);
    exitBtn->setToolTip(trText("Quitter le plein écran (Échap)"));

    overlay_ = overlay;
    host_ = host;
    restorePage_ = playerPage;
    exitBtn_ = exitBtn;
    video_ = video;
    tabId_ = tabId;

    video->setParent(overlay);
    host->installEventFilter(this);
    overlay->installEventFilter(this);
    connect(exitBtn, &QPushButton::clicked, this, [this]() { exit(); });
    auto* esc = new QShortcut(QKeySequence(Qt::Key_Escape), overlay);
    connect(esc, &QShortcut::activated, this, [this]() { exit(); });

    overlay->show();
    overlay->raise();
    layoutOverlay();
    video->show();
    exitBtn->raise();
    exitBtn->setFocus(Qt::OtherFocusReason);
}

void FullscreenViewer::exit(bool restore) {
    if (!overlay_) {
        tabId_.clear();
        return;
    }
    if (QWidget* host = host_.data())
        host->removeEventFilter(this);
    QWidget* overlay = overlay_.data();
    overlay->removeEventFilter(this);
    VideoWidget* video = video_.data();
    QWidget* restorePage = restorePage_.data();
    overlay_.clear();
    host_.clear();
    restorePage_.clear();
    exitBtn_.clear();
    video_.clear();
    tabId_.clear();
    if (restore && video && restorePage) {
        video->setParent(restorePage);
        if (auto* lay = qobject_cast<QVBoxLayout*>(restorePage->layout())) {
            lay->insertWidget(0, video, 1);
        } else if (QLayout* lay2 = restorePage->layout()) {
            lay2->addWidget(video);
        } else {
            video->setGeometry(restorePage->rect());
        }
        video->show();
        overlay->hide();
        overlay->deleteLater();
        return;
    }
    // Au shutdown/destructeur, detruire l'overlay immediatement : un
    // deleteLater resterait en file Qt apres le retour de relaiqt_shutdown,
    // alors que Go va decharger la DLL.
    delete overlay;
}

void FullscreenViewer::layoutOverlay() {
    if (!overlay_)
        return;
    if (QWidget* host = host_.data()) {
        const QRect r = host->rect();
        if (overlay_->geometry() != r)
            overlay_->setGeometry(r);
    }
    if (video_ && video_->geometry() != overlay_->rect())
        video_->setGeometry(overlay_->rect());
    if (exitBtn_) {
        const QSize sz = exitBtn_->sizeHint();
        const int margin = 16;
        const QRect er(overlay_->width() - sz.width() - margin, margin, sz.width(), sz.height());
        if (exitBtn_->geometry() != er)
            exitBtn_->setGeometry(er);
        exitBtn_->raise();
    }
}

bool FullscreenViewer::eventFilter(QObject* watched, QEvent* event) {
    if (event->type() == QEvent::Resize && overlay_ && (watched == host_.data() || watched == overlay_.data()))
        layoutOverlay();
    return QObject::eventFilter(watched, event);
}
