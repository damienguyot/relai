#pragma once

#include <QImage>
#include <QJsonObject>
#include <QString>
#include <QWidget>

#include "theme.h"

QString qtDataDir();
void qtLog(const QString& msg);
bool qtDebugMarker(const QString& name);

// Envoie une commande au plugin Go et renvoie la reponse JSON.
QString qtCommand(const QString& cmd, const QJsonObject& payload = QJsonObject());

// Affiche et active la page Stream (viewer) dans le panneau droit TS3.
void qtFocusStreamViewer();

// Ferme l'onglet viewer d'un flux dans la page Stream (sans commande Go).
void qtCloseStreamTab(const QString& id);

// Dialogues natifs (style TS3 via la QSS applicative).
bool runShareDialog(QWidget* parent, const QJsonObject& state, const QJsonObject& sources, QJsonObject* outPayload);
bool runOptionsDialog(QWidget* parent, const QJsonObject& state, bool* outShareAudio, bool* outExclude,
                      bool* outPlayStreamStartSound, bool* outPlayStreamStopSound, QString* outStreamStartSoundFile,
                      QString* outStreamStopSoundFile, QString* outLanguage, bool* outShowUpdateAlert);

class StreamPageUi;

StreamPageUi* createStreamPage(QWidget* parent, const Theme& theme);
void updateStreamPage(StreamPageUi* page, const QJsonObject& state);
void setStreamPageFrame(StreamPageUi* page, const QImage& image);
