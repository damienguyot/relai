#pragma once

#include <QMenu>

#include <functional>

class QAction;
class QLabel;
class QSlider;

// Menu contextuel classique du viewer de stream (QMenu natif, style
// TeamSpeak) : arreter le visionnage, plein ecran, informations video,
// volume du stream (slider) et muet (action cochable). Aucune feuille de style
// propre : le menu herite du theme QSS/palette de TeamSpeak.
class ViewerContextMenu : public QMenu {
public:
    explicit ViewerContextMenu(QWidget* parent = nullptr);

    void setOnStop(std::function<void()> callback) {
        onStop_ = std::move(callback);
    }
    void setOnVolume(std::function<void(int)> callback) {
        onVolume_ = std::move(callback);
    }
    void setOnMuted(std::function<void(bool)> callback) {
        onMuted_ = std::move(callback);
    }
    void setOnFullscreen(std::function<void()> callback) {
        onFullscreen_ = std::move(callback);
    }
    void setOnVideoInfo(std::function<void()> callback) {
        onVideoInfo_ = std::move(callback);
    }

    void setVolume(int volume);
    void setMuted(bool muted);
    void showAt(const QPoint& globalPos);

private:
    QAction* stopAction_ = nullptr;
    QAction* fullscreenAction_ = nullptr;
    QAction* videoInfoAction_ = nullptr;
    QAction* muteAction_ = nullptr;
    QSlider* volumeSlider_ = nullptr;
    QLabel* volumeValue_ = nullptr;
    bool updating_ = false;
    std::function<void()> onStop_;
    std::function<void(int)> onVolume_;
    std::function<void(bool)> onMuted_;
    std::function<void()> onFullscreen_;
    std::function<void()> onVideoInfo_;
};
