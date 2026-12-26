#pragma once

#include <QJsonObject>
#include <QWidget>

#include <functional>

class QLabel;
class QTimer;
struct Theme;

// Petite fenetre "Information video" ouverte depuis le menu contextuel du
// viewer. Elle interroge periodiquement la commande Go video_info et affiche
// les statistiques reseau/decodage de la piste active, aux couleurs du theme
// TS3 actif (fond et police).
class VideoInfoWindow : public QWidget {
public:
    VideoInfoWindow(QWidget* parent, const Theme& theme);

    void setProvider(std::function<QJsonObject()> provider);
    void refresh();

private:
    std::function<QJsonObject()> provider_;
    QTimer* timer_ = nullptr;
    QLabel* bitrate_ = nullptr;
    QLabel* packetLoss_ = nullptr;
    QLabel* frameTime_ = nullptr;
    QLabel* retransmitRate_ = nullptr;
    QLabel* decodeTime_ = nullptr;
    QLabel* packetsReceived_ = nullptr;
    QLabel* bytesReceived_ = nullptr;
    QLabel* packetsRetransmitted_ = nullptr;
    QLabel* bytesRetransmitted_ = nullptr;
    QLabel* decoder_ = nullptr;
    QLabel* tlsVersion_ = nullptr;
};
