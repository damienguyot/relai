#pragma once

#include <QImage>
#include <QJsonObject>
#include <QList>
#include <QObject>
#include <QPoint>
#include <QPointer>
#include <QString>
#include <QTimer>
#include <QWidget>

#include "stream_fullscreen.h"
#include "stream_stats.h"
#include "theme.h"
#include "video_info.h"
#include "widgets.h"

class QCheckBox;
class QComboBox;
class QEvent;
class QLabel;
class QLineEdit;
class QListWidget;
class QPlainTextEdit;
class QPushButton;
class QSpinBox;
class QStackedWidget;
class QTabBar;
class QTabWidget;

class StreamPageUi : public QObject {
public:
    StreamPageUi(QWidget* parent, const Theme& theme);
    ~StreamPageUi() override;
    QWidget* page() const {
        return page_;
    }

    void applyState(const QJsonObject& state);
    void setFrame(const QImage& image);
    void closeStreamTabById(const QString& id);

private:
    struct StreamTab {
        QString id;
        QString title;
        QPointer<QWidget> page;
        QPointer<VideoWidget> video;
    };

    QWidget* buildPage(QWidget* parent);
    QWidget* buildListPage(QWidget* parent);
    QWidget* buildMyStreamPage(QWidget* parent);
    QWidget* buildMyStreamDebugTab(QWidget* parent);
    QWidget* buildPlayerPage(StreamTab& tab, QWidget* parent);
    void syncMyStreamTab(bool publishActive);
    void startMyStreamDebugLog();
    void stopMyStreamDebugLog();
    void refreshMyStreamDebugLog();
    void applyMyStreamState(const QJsonObject& state);
    void applyMyStreamSettings();
    void rebuildStreams(const QJsonObject& state, const QString& keepId);
    void rebuildRequests(const QJsonObject& state, const QString& keepId);
    QString selectedStreamId() const;
    QString selectedStreamLabel() const;
    QString selectedRequestId() const;
    QString titleForStream(const QJsonObject& state, const QString& id) const;
    QString labelForStream(const QJsonObject& state, const QString& id) const;
    bool myStreamTabVisible() const;
    int streamTabOffset() const;
    int tabIndexForId(const QString& id) const;
    int streamTabIndexForId(const QString& id) const;
    QString idAtTab(int tabIdx) const;
    StreamTab* findStreamTab(const QString& id);
    void ensureStreamTab(const QString& id, const QString& label, bool select, bool sendWatch);
    void closeStreamTab(int index, bool sendLeave);
    void leaveActiveStream();
    void sendCommand(const QString& cmd, const QJsonObject& payload = QJsonObject());
    void watchSelected();
    void openShareDialog();
    void openOptionsDialog();
    void openVideoInfoWindow();
    void openViewerContextMenu(const QString& tabId, const QPoint& globalPos);
    void syncPlayerControls(const QJsonObject& state);
    void enterFullscreen(const QString& tabId);

    Theme theme_;
    FullscreenViewer fullscreen_;
    QPointer<QWidget> page_;
    QPointer<QTabBar> tabs_;
    QPointer<QStackedWidget> stack_;
    QPointer<QWidget> listPage_;
    QPointer<QLabel> streamsCountLabel_;
    QPointer<QListWidget> streamList_;
    QPointer<QWidget> myStreamPage_;
    QPointer<QTabWidget> myStreamTabs_;
    QPointer<StreamStatsPage> myStreamStatsPage_;
    QPointer<QPlainTextEdit> myStreamDebugLog_;
    QPointer<QTimer> myStreamDebugTimer_;
    qint64 myStreamDebugOffset_ = 0;
    bool myStreamDebugReady_ = false;
    bool myStreamDebugFilterVerbose_ = false;
    qint64 myStreamDebugFilterStartedAt_ = 0;
    QPointer<QLabel> myStreamStatusLabel_;
    QPointer<QLineEdit> myStreamNameEdit_;
    QPointer<QComboBox> myStreamAccessibility_;
    QPointer<QSpinBox> myStreamViewerLimit_;
    QPointer<QSpinBox> myStreamBitrate_;
    QPointer<QComboBox> myStreamFps_;
    QPointer<QComboBox> myStreamResolution_;
    QPointer<QCheckBox> myStreamDebugChk_;
    QPointer<QLabel> myStreamCodecLabel_;
    QPointer<QLabel> myStreamAudioLabel_;
    QPointer<QListWidget> myStreamViewers_;
    QPointer<QListWidget> myStreamWaiting_;
    QPointer<QPushButton> myStreamAcceptBtn_;
    QPointer<QPushButton> myStreamDenyBtn_;
    QPointer<QTimer> myStreamApplyTimer_;
    QPointer<QPushButton> watchBtn_;
    QPointer<QPushButton> leaveBtn_;
    QPointer<QWidget> requestsSection_;
    QPointer<QLabel> requestsCountLabel_;
    QPointer<QListWidget> reqList_;
    QPointer<QPushButton> acceptBtn_;
    QPointer<QPushButton> denyBtn_;
    QPointer<QPushButton> shareBtn_;
    QPointer<QPushButton> pauseBtn_;
    QPointer<QPushButton> stopBtn_;
    QPointer<QPushButton> optionsBtn_;
    QPointer<QLabel> publishStatusLabel_;
    QList<StreamTab> streamTabs_;
    QTimer* volumeTimer_ = nullptr;
    int pendingVolume_ = 100;
    QJsonObject state_;
    QString lastViewingId_;
    QPointer<QWidget> viewerMenu_;
    QPointer<VideoInfoWindow> videoInfoWindow_;
    QString viewerMenuTabId_;
    bool updating_ = false;
    bool updatingTabs_ = false;
    bool updatingMyStream_ = false;
};
