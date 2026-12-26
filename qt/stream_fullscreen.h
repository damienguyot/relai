#pragma once

#include <QEvent>
#include <QObject>
#include <QPointer>
#include <QString>

class QPushButton;
class QWidget;
class VideoWidget;
struct Theme;

// Mode plein ecran embarque du viewer : reparente le VideoWidget dans un
// overlay enfant de la fenetre TeamSpeak, suit ses redimensionnements,
// fournit le bouton de sortie et Echap, puis restaure le widget dans la page
// du player. Encapsule tout l'etat overlay hors de StreamPageUi.
class FullscreenViewer : public QObject {
public:
    explicit FullscreenViewer(QObject* parent = nullptr);
    ~FullscreenViewer() override;

    bool isActive() const;
    QString tabId() const;
    void enter(QWidget* host, const QString& tabId, QWidget* playerPage, VideoWidget* video, const Theme& theme);
    void exit(bool restore = true);

protected:
    bool eventFilter(QObject* watched, QEvent* event) override;

private:
    void layoutOverlay();

    QPointer<QWidget> overlay_;
    QPointer<QWidget> host_;
    QPointer<QWidget> restorePage_;
    QPointer<QPushButton> exitBtn_;
    QPointer<VideoWidget> video_;
    QString tabId_;
};
