#pragma once

#include <QJsonObject>
#include <QString>

class QImage;

// Cycle de vie des panneaux injectes dans chaque ServerView TS3 : remplacement
// de l'InfoFrame par les onglets Informations/Stream, pastille de direct, menu
// contextuel client et livraison d'etat/frames.
void qtInjectPanels();
void qtApplyStateToPanels(const QJsonObject& state);
void qtApplyFrameToPanels(const QImage& image);
void qtShowPanelTab(const QString& tab);
void qtShutdownPanels();
